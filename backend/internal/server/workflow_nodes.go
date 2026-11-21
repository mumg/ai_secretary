package server

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

func newWorkflowSandboxPool(ctx context.Context, s *Server, schema string) (*pgxpool.Pool, error) {
	cfg := s.Pool.Config().Copy()
	cfg.ConnConfig.RuntimeParams["search_path"] = store.Quote(schema) + ",public"
	cfg.MaxConns = 4
	return pgxpool.NewWithConfig(ctx, cfg)
}
func (q *request) workflowSandbox() string {
	if q.workflowRoot == "" {
		q.workflowRoot = str(q.one("SELECT current_schema() AS name"), "name")
	}
	schema := "wf_sim_" + strings.ReplaceAll(newID(), "-", "")
	q.exec("CREATE SCHEMA " + store.Quote(schema))
	tables := q.rows(`SELECT tablename FROM pg_tables WHERE schemaname=$1 AND tablename NOT LIKE 'wf_%' ORDER BY tablename`, q.workflowRoot)
	for _, t := range tables {
		name := str(t, "tablename")
		dst := store.Quote(schema) + "." + store.Quote(name)
		src := store.Quote(q.workflowRoot) + "." + store.Quote(name)
		q.exec("CREATE TABLE " + dst + " (LIKE " + src + " INCLUDING DEFAULTS INCLUDING GENERATED INCLUDING IDENTITY INCLUDING CONSTRAINTS INCLUDING INDEXES)")
		cols := []string{}
		for _, col := range q.rows(`SELECT column_name FROM information_schema.columns WHERE table_schema=$1 AND table_name=$2 AND is_generated='NEVER' ORDER BY ordinal_position`, q.workflowRoot, name) {
			cols = append(cols, store.Quote(str(col, "column_name")))
		}
		list := strings.Join(cols, ",")
		q.exec("INSERT INTO " + dst + " (" + list + ") OVERRIDING SYSTEM VALUE SELECT " + list + " FROM " + src)
	}
	// LIKE intentionally omits triggers and foreign keys. Sequence defaults must
	// also be private: no simulation insert may advance a live sequence.
	for _, col := range q.rows(`SELECT table_name,column_name FROM information_schema.columns WHERE table_schema=$1 AND column_default LIKE 'nextval(%'`, schema) {
		table, column := str(col, "table_name"), str(col, "column_name")
		seq := store.Quote(schema) + "." + store.Quote(table+"_"+column+"_simseq")
		q.exec("CREATE SEQUENCE " + seq)
		q.exec("SELECT setval($1::regclass,coalesce((SELECT max("+store.Quote(column)+") FROM "+store.Quote(schema)+"."+store.Quote(table)+"),0)+1,false)", seq)
		q.exec("ALTER TABLE " + store.Quote(schema) + "." + store.Quote(table) + " ALTER COLUMN " + store.Quote(column) + " SET DEFAULT nextval('" + strings.ReplaceAll(seq, "'", "''") + "'::regclass)")
	}

	for _, col := range q.rows(`SELECT table_name,column_name FROM information_schema.columns WHERE table_schema=$1 AND is_identity='YES'`, schema) {
		table, column := str(col, "table_name"), str(col, "column_name")
		seq := q.one("SELECT pg_get_serial_sequence($1,$2) AS name", store.Quote(schema)+"."+store.Quote(table), column)
		q.exec("SELECT setval($1::regclass,coalesce((SELECT max("+store.Quote(column)+") FROM "+store.Quote(schema)+"."+store.Quote(table)+"),0)+1,false)", seq["name"])
	}
	for _, view := range q.rows(`SELECT viewname,definition FROM pg_views WHERE schemaname=$1`, q.workflowRoot) {
		sql := strings.ReplaceAll(str(view, "definition"), store.Quote(q.workflowRoot)+".", store.Quote(schema)+".")
		sql = strings.ReplaceAll(sql, q.workflowRoot+".", store.Quote(schema)+".")
		q.exec("CREATE VIEW " + store.Quote(schema) + "." + store.Quote(str(view, "viewname")) + " AS " + sql)
	}
	return schema
}
func workflowParameter(v any, env M) any {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "=") {
		return workflowPath(env, strings.TrimPrefix(s, "="))
	}
	return v
}
func (q *request) workflowExecuteNode(n workflowNode, env, step, run M) (state string, ports []int) {
	defer func() {
		if state == "COMPLETED" {
			q.toolTimeContext(env)
		}
	}()
	return q.workflowExecuteNodeBody(n, env, step, run)
}

func (q *request) workflowExecuteNodeBody(n workflowNode, env, step, run M) (string, []int) {
	if n.Type == "builtin.chat.answer" {
		if len(obj(obj(env, "context"), "session_turn")) > 0 {
			return q.workflowSessionChat(env, step, run)
		}
		return q.workflowChatAnswer(n, env, step, run)
	}
	if n.Type == "core.chat_program" {
		fail(422, "Сохранённые программы чата больше не поддерживаются: шаги поручения выполняет модель. Пересоздайте функцию из инструментов каталога")
	}
	if n.Type == "core.workflow.save" {
		return q.workflowSaveFunction(n, env, step, run)
	}
	if strings.HasPrefix(n.Type, "function:") {
		return q.workflowCallFunction(n, env, step, run)
	}
	if strings.HasPrefix(n.Type, "core.calendar.") {
		return q.executeCalendarTool(n, env, step, run)
	}
	if strings.HasPrefix(n.Type, "core.processing.") {
		return q.executeProcessingTool(n, env, step, run)
	}
	c := obj(env, "context")
	p := n.Parameters
	if q.workflowBackgroundNode(n, env) {
		return "COMPLETED", []int{0}
	}
	if strings.HasPrefix(n.Type, "builtin.event.") {
		if q.workflowEventStage(strings.TrimPrefix(n.Type, "builtin.event."), env) {
			if boolean(obj(env, "context"), "waiting_resources") {
				delete(obj(env, "context"), "waiting_resources")
				q.wfExec(`UPDATE wf_steps SET next_at=now()+interval '5 seconds' WHERE id=$1`, step["id"])
				return "WAITING_TIME", []int{}
			}
			q.wfExec(`UPDATE wf_steps SET state='SKIPPED',updated_at=now() WHERE run_id=$1 AND state IN ('PENDING','BLOCKED')`, run["id"])
		}
		return "COMPLETED", []int{0}
	}
	switch n.Type {
	case "core.optional":
		return q.workflowOptional(n, env, step, run)
	case "core.javascript":
		env["context"] = workflowJavaScript(q.Context, n, env)
		return "COMPLETED", []int{0}
	case "builtin.meeting_mail.send":
		// Compatibility for already running, pinned graphs; not a palette component.
		mailing := q.one(`SELECT * FROM meeting_result_mailings WHERE id=$1`, obj(env, "original")["id"])
		if mailing["status"] == "SENT" || mailing["status"] == "DRAFT" {
			c["mail_delivery"] = pick(mailing, "id", "status", "sent_at")
			return "COMPLETED", []int{0}
		}
		if mailing["status"] != "PENDING" && obj(step, "operation")["kind"] != "send_mail" {
			fail(409, "Доставка требует проверки перед продолжением")
		}
		for _, d := range workflowBackgroundDefaults() {
			if d["id"] != "builtin.meeting_mail" {
				continue
			}
			g := d["graph"].(workflowGraph)
			env["context"] = workflowJavaScript(q.Context, g.Nodes[2], env)
			n.Type, n.Parameters = "core.send_mail", g.Nodes[3].Parameters
		}
		return q.workflowSendMail(n, env, step, run)
	case "core.confluence.publish":
		return q.workflowConfluencePublish(n, env, step, run)
	case "core.files.preview":
		return q.workflowArtifactPreview(n, env, step, run)
	case "core.files.text_preview", "core.files.download_link":
		return q.workflowArtifactFilePresentation(n, env, step, run)
	case "core.files.list", "core.files.read_text":
		parameters := workflowNodeParameters(n)
		for key, value := range parameters {
			parameters[key] = workflowParameter(value, env)
		}
		if n.Type == "core.files.read_text" {
			obj(env, "context")["tool_result"] = q.hostFileReadText(parameters)
		} else {
			obj(env, "context")["tool_result"] = q.hostFileList(parameters)
		}
		return "COMPLETED", []int{0}
	case "core.chat_context.save", "core.chat_context.patch", "core.chat_context.read", "core.chat_context.list", "core.chat_context.read_message", "core.chat_context.list_messages", "core.chat_context.remember", "core.chat_context.search", "core.chat_context.read_preview", "core.chat_context.read_source":
		return q.workflowChatContextTool(n, env, step, run)
	case "core.memory.save", "core.memory.search", "core.memory.read", "core.memory.forget", "core.memory.clear":
		return q.workflowMemoryTool(n, env, step, run)
	case chatAIInstructionAppendTool:
		return q.workflowAppendAIInstruction(n, env, step, run)
	case "core.knowledge.list", "core.knowledge.read", "core.knowledge.diagnose", "core.knowledge.ignore", "core.knowledge.reanalyze", "core.knowledge.reanalyze_folder":
		return q.workflowKnowledgeTool(n, env)
	case "core.knowledge.objects":
		return q.workflowKnowledgeObjects(n, env)
	case "core.knowledge.extract":
		return q.workflowKnowledgeExtract(n, env)
	case "core.links.search", "core.links.list", "core.links.read", "core.links.create", "core.links.remove":
		return q.workflowContextLinks(n, env)
	case "core.archive.search":
		return q.workflowArchiveSearch(n, env)
	case "core.skills.activate":
		return q.workflowActivateSkill(n, env)
	case "core.skills.search", "core.skills.read", "core.skills.read_file", "core.skills.preview", "core.skills.save":
		return q.workflowSkillTool(n, env)
	case "core.assignments.explain", "core.application.capabilities", "core.tools.search", "core.people.request", "core.people.wait", "core.execution.interrupt_wait", "core.execution.wait", "core.context.refresh", "core.execution.result", "core.system.diagnose", "core.local_models.diagnose", "core.local_models.restart":
		return q.workflowExecutionTool(n, env, step, run)
	case "core.send_mail":
		return q.workflowSendMail(n, env, step, run)
	case "core.loop":
		return q.workflowLoop(n, env, step, run)
	case "core.await_children":
		counts := q.wfOne(`SELECT count(*) FILTER(WHERE state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')) AS pending,count(*) FILTER(WHERE state IN ('CANCELLED','REJECTED','FAILED')) AS failed FROM wf_runs WHERE parent_id=$1`, run["id"])
		if num(counts, "pending") > 0 {
			q.wfExec(`UPDATE wf_steps SET next_at=now()+interval '1 second' WHERE id=$1`, step["id"])
			return "WAITING_CHILDREN", []int{}
		}
		if num(counts, "failed") > 0 {
			fail(409, "A child process failed or was rejected")
		}

	case "builtin.mr_review":
		if run["legacy_run_id"] == nil {
			fail(422, "Select a merge-request workflow event")
		}
		legacy := q.one(`SELECT * FROM workflow_runs WHERE id=$1`, run["legacy_run_id"])
		switch str(legacy, "state") {
		case "COMPLETED":
			c["review"] = legacy["result"]
		case "FAILED", "STALE":
			fail(409, bounded(str(legacy, "error"), 1000))
		default:
			q.wfExec(`UPDATE wf_steps SET next_at=now()+interval '2 seconds' WHERE id=$1`, step["id"])
			return "WAITING_TIME", []int{}
		}

	case "core.trigger", "core.merge", "core.finish":
	case "core.set":
		original := workflowClone(env)
		values := obj(p, "values")
		paths := []string{}
		for path := range values {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			workflowSet(env, path, workflowParameter(values[path], original))
		}

	case "core.condition":
		value := workflowPath(env, str(p, "path"))
		expected := workflowParameter(p["value"], env)
		yes := false
		switch str(p, "operator") {
		case "exists":
			yes = value != nil
		case "contains":
			yes = strings.Contains(fmt.Sprint(value), fmt.Sprint(expected))
		case "not_equals":
			yes = string(workflowJSON(value)) != string(workflowJSON(expected))
		case "greater":
			yes = numberValue(value) > numberValue(expected)
		default:
			yes = string(workflowJSON(value)) == string(workflowJSON(expected))
		}
		if yes {
			return "COMPLETED", []int{0}
		}
		return "COMPLETED", []int{1}
	case "core.review":
		title := str(p, "title")
		if title == "" {
			title = str(env, "title")
		}
		sourceURL := reviewSourceURL(workflowParameter(p["source_url"], env))
		choice := reviewChoice(p, env)
		proposal := workflowParameter(p["proposal"], env)
		delete(c, "review_proposal")
		if proposal != nil {
			c["review_proposal"] = proposal
		}
		q.wfExec(`INSERT INTO wf_reviews(id,run_id,step_id,title,description,envelope,source_url,choice) VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(step_id) DO NOTHING`, newID(), run["id"], step["id"], title, str(p, "description"), workflowJSON(env), sourceURL, workflowJSON(choice))
		return "WAITING_REVIEW", []int{}
	case "core.wait":
		if !boolean(obj(step, "operation"), "timer_set") {
			seconds := num(p, "seconds")
			if seconds < 0 || seconds > 31536000 {
				fail(422, "Invalid wait duration")
			}
			q.wfExec(`UPDATE wf_steps SET next_at=now()+$2*interval '1 second',operation='{"timer_set":true}' WHERE id=$1`, step["id"], seconds)
			return "WAITING_TIME", []int{}
		}
	case "core.create_task":
		if !q.workflowInternalToolApproved(n, env, step, run) {
			return "WAITING_REVIEW", []int{}
		}
		// Queued executions retain their old graph snapshot after an update.
		if workflowLegacyMeetingFallback(run) {
			return "COMPLETED", []int{0}
		}
		values := M{"title": str(env, "title"), "description": str(c, "description"), "manually_created": false}
		for _, key := range []string{"title", "description", "due_at", "priority", "status", "evidence", "source_event_id"} {
			if value, ok := p[key]; ok {
				values[key] = workflowParameter(value, env)
			}
		}
		validateTask(values, true)
		if _, ok := values["due_at"]; ok {
			values["due_at"] = q.normalizeDue(values["due_at"])
		}
		var row M
		if id := str(values, "source_event_id"); id != "" {
			if !validUUID(id) {
				fail(422, "Некорректный ID исходного объекта задачи")
			}
			q.get("communication_events", id)
			if boolean(p, "reuse_source_task") {
				q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
				if existing := q.rows(`SELECT id FROM tasks WHERE source_event_id=$1 ORDER BY created_at,id LIMIT 1`, id); len(existing) > 0 {
					row = q.updateTask(existing[0]["id"], values)
				}
			}
		}
		if row == nil {
			row = q.createTask(values)
		}
		c["created_task"] = row
	case "core.create_assignment":
		if !q.workflowInternalToolApproved(n, env, step, run) {
			return "WAITING_REVIEW", []int{}
		}
		values := M{"title": str(env, "title"), "status": "IN_REVIEW", "assignee_name": "", "assignee_email": ""}
		for _, key := range []string{"title", "description", "expected_result", "assignee_name", "assignee_email", "due_at", "status"} {
			if value, ok := p[key]; ok {
				values[key] = workflowParameter(value, env)
			}
		}
		textField(values, "title", 1, 500, true)
		if _, ok := values["due_at"]; ok {
			values["due_at"] = q.normalizeDue(values["due_at"])
		}
		row := q.createDelegation(values)
		c["created_assignment"] = row
	case "core.task.confirm", "core.task.reject":
		id := str(obj(env, "original"), "id")
		if !validUUID(id) {
			fail(422, "Task reference required")
		}
		row := q.get("tasks", id)
		if row["status"] == "NEEDS_CONFIRMATION" {
			status := "NEW"
			if n.Type == "core.task.reject" {
				status = "CANCELLED"
			}
			values := pick(obj(c, "task"), "title", "description", "priority", "due_at")
			validateTask(values, false)
			if _, ok := values["due_at"]; ok {
				values["due_at"] = q.normalizeDue(values["due_at"])
			}
			values["status"] = status
			row = q.updateTask(id, values)
		}
		c["task"] = row
	case "core.assignment.confirm", "core.assignment.reject":
		id := str(obj(env, "original"), "id")
		if !validUUID(id) {
			fail(422, "Assignment reference required")
		}
		row := q.get("delegations", id)
		if row["status"] == "IN_REVIEW" {
			status := "ASSIGNED"
			if n.Type == "core.assignment.reject" {
				status = "CANCELLED"
			}
			values := pick(obj(c, "assignment"), "title", "description", "expected_result", "assignee_name", "assignee_email", "due_at")
			textField(values, "title", 1, 500, false)
			if _, ok := values["due_at"]; ok {
				values["due_at"] = q.normalizeDue(values["due_at"])
			}
			values["status"], values["manual_status_at"] = status, q.now()
			q.insert("delegation_history", M{"delegation_id": id, "old_status": row["status"], "new_status": status, "actor": "USER", "explanation": "Решение принято в workflow"})
			row = q.update("delegations", id, values)
		}
		c["assignment"] = row
	case "core.plan":
		q.rebuildPlan()
	case "core.address_book.search":
		query, _ := workflowParameter(p["query"], env).(string)
		textField(M{"query": query}, "query", 2, 320, true)
		if run["mode"] != "live" {
			c["address_book"] = M{"items": []M{}, "complete": false, "truncated": false, "simulated": true}
		} else {
			c["address_book"] = q.searchAddressBook(query, 100)
		}
	case "core.llm":
		if str(p, "purpose") == "code_review" {
			return q.workflowSkillMRReview(n, env, step, run)
		}
		purpose := str(p, "purpose")
		if purpose == "" {
			purpose = "message_analysis"
		}
		schema := str(p, "schema")
		if schema == "" {
			schema = "AnalysisResult"
		}
		response := must(q.analyze(AnalysisRequest{Scope: &AnalysisScope{ID: run["id"], Key: n.ID}, Purpose: AnalysisPurpose(purpose), Prompt: str(p, "prompt"), Input: q.workflowSkillInput(env), Schema: schema}))
		c["analysis"] = response.Value
	case "core.publish":
		return q.workflowPluginNode(n, env, step, run, str(p, "component"))
	default:
		return q.workflowPluginNode(n, env, step, run, n.Type)
	}
	env["context"] = c
	return "COMPLETED", []int{0}
}
func numberValue(v any) float64 { return num(M{"v": v}, "v") }
func (q *request) createDelegation(values M) M {
	source := ""
	if validUUID(str(values, "source_event_id")) {
		source = str(q.get("communication_events", values["source_event_id"]), "source_id")
	}
	values = q.directoryAssignee(source, values)
	row := q.insert("delegations", values)
	q.workflowEmit("assignment.created", row)
	return row
}

func (q *request) workflowPluginNode(n workflowNode, env, step, run M, componentID string) (string, []int) {
	c, p := obj(env, "context"), workflowNodeParameters(n)
	if n.Type == "core.publish" {
		p = obj(n.Parameters, "config")
	}
	catalog := q.workflowCatalog()
	var component M
	for _, item := range catalog {
		if item["id"] == componentID {
			component = item
		}
	}
	if component == nil || (len(n.Component) > 0 && n.Component["digest"] != component["digest"]) {
		fail(409, "The pinned workflow component version is unavailable")
	}
	parametersResolved := false
	if p["context_patch"] != nil && str(p, "context_id") != "" && boolean(component, "tool") {
		for k, v := range p {
			p[k] = workflowParameter(v, env)
		}
		if problem := workflowSchemaProblem(obj(component, "parameters_schema"), p); problem != "" {
			fail(422, "Tool arguments do not match its schema: "+problem)
		}
		parametersResolved = true
	}
	sideEffects := boolean(component, "side_effects") || p["context_patch"] != nil && str(p, "context_id") != ""
	gateComponent := component
	if p["context_patch"] != nil && str(p, "context_id") != "" {
		c["proposed_action"] = M{"tool": n.Name, "arguments": p}
		gateComponent = workflowClone(component)
		gateComponent["reads"] = []string{"context.proposed_action"}
	}
	if sideEffects && !q.workflowActionFresh(run) {
		fail(409, "The action object changed; restart with the current revision")
	}
	if sideEffects && !q.workflowEffectApproved(n, env, step, run, gateComponent) {
		return "WAITING_REVIEW", []int{}
	}
	if run["mode"] == "simulation" && sideEffects {
		c["simulated_action"] = M{"component": componentID, "parameters": p}
		return "COMPLETED", []int{0}
	}
	if run["mode"] == "simulation" && !boolean(component, "simulation_safe") {
		fail(422, "Component does not declare simulation support")
	}
	if boolean(component, "tool") && !parametersResolved {
		for k, v := range p {
			p[k] = workflowParameter(v, env)
		}
		if problem := workflowSchemaProblem(obj(component, "parameters_schema"), p); problem != "" {
			fail(422, "Tool arguments do not match its schema: "+problem)
		}
	}
	p, contextRef, mutation := q.chatContextPluginParameters(component, p, env, run)
	if contextRef != nil {
		if problem := workflowSchemaProblem(obj(component, "parameters_schema"), p); problem != "" {
			fail(422, "Рабочий контекст не соответствует инструменту: "+problem)
		}
	}
	if problem := q.workflowToolInspectionProblem(component, p, contextRef, env, run, mutation != nil); problem != "" {
		fail(422, problem)
	}
	if str(component, "preview_format") != "" {
		if str(run, "object_type") != "chat" || run["mode"] != "live" {
			fail(422, "Предпросмотр доступен в AI-чате")
		}
		q.previewSession(obj(env, "original"))
		if component["preview_format"] == "slides" {
			// Compatibility with the original source-coupled preview protocol.
			p = previewParameters(p)
		}
	}
	if mutation != nil {
		saved := q.chatContextCommitMutation(mutation, env, step, run)
		contextRef = pick(saved, "id", "revision", "title", "applied_changes")
		contextRef["previous_revision"] = mutation.revision
	}
	if str(component, "mcp_source_id") != "" {
		q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(M{"kind": "mcp", "status": "PENDING", "source_id": component["mcp_source_id"], "remote_name": component["mcp_tool_name"], "component": component["id"], "digest": component["digest"], "parameters": p, "side_effects": true, "idempotent": false}))
		return "WAITING_PLUGIN", []int{}
	}
	q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(M{"plugin_id": component["plugin_id"], "component": component["id"], "digest": component["digest"], "parameters": p, "mode": run["mode"], "side_effects": sideEffects, "idempotent": component["idempotent"]}))
	if str(component, "preview_format") != "" || contextRef != nil || str(component, "context_patch_output") != "" {
		op := obj(q.wfOne("SELECT operation FROM wf_steps WHERE id=$1", step["id"]), "operation")
		if field := str(component, "context_patch_output"); field != "" {
			op["context_patch_output"] = field
		}
		if str(component, "preview_format") != "" {
			op["preview_action"] = "render"
			op["preview_format"] = component["preview_format"]
		}
		if contextRef != nil {
			op["context_ref"] = contextRef
			if str(component, "context_patch_output") != "" {
				row := q.chatContextRecord(str(contextRef, "id"), q.previewSession(obj(env, "original")), false)
				keys := []string{}
				for key := range obj(row, "value") {
					keys = append(keys, key)
				}
				op["context_source_keys"] = keys
			}
		}
		q.wfExec("UPDATE wf_steps SET operation=$2 WHERE id=$1", step["id"], workflowJSON(op))
	}
	return "WAITING_PLUGIN", []int{}
}
