package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

var workflowTables = []string{"wf_definitions", "wf_versions", "wf_runs", "wf_steps", "wf_history", "wf_reviews", "wf_sessions"}

// This lease covers the gap between committing a claim and entering its
// execution transaction. Execution itself locks the run and step until its
// result commits, so even an arbitrarily long LLM call cannot be reclaimed.
const workflowStepClaimLease = 30 * time.Second

func (q *request) wfSQL(sql string) string {
	if q.workflowRoot == "" {
		q.workflowRoot = str(q.one("SELECT current_schema() AS name"), "name")
	}
	for _, t := range workflowTables {
		sql = strings.ReplaceAll(sql, t, store.Quote(q.workflowRoot)+"."+t)
	}
	return sql
}
func (q *request) wfExec(sql string, args ...any)     { q.exec(q.wfSQL(sql), args...) }
func (q *request) wfRows(sql string, args ...any) []M { return q.rows(q.wfSQL(sql), args...) }
func (q *request) wfOne(sql string, args ...any) M    { return q.one(q.wfSQL(sql), args...) }
func (q *request) wfHistory(run, step any, node, kind string, data any) {
	q.wfExec(`INSERT INTO wf_history(run_id,step_id,node_id,kind,data) VALUES($1,$2,$3,$4,$5)`, run, step, node, kind, workflowJSON(data))
}
func (q *request) workflowStart(def M, g workflowGraph, entry string, input M, key, mode, kind, objectID, sandbox string, parent any) M {
	workflowRequireEditable(q.wfOne(`SELECT deleted_at FROM wf_definitions WHERE id=$1 FOR KEY SHARE`, def["id"]))

	if parent != nil {
		lineage := q.wfOne(`WITH RECURSIVE chain AS (SELECT id,parent_id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id,r.parent_id FROM wf_runs r JOIN chain c ON c.parent_id=r.id) SELECT count(*) AS depth,(SELECT id FROM chain WHERE parent_id IS NULL LIMIT 1) AS root_id FROM chain`, parent)
		q.exec(`SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "workflow-tree:"+str(lineage, "root_id"))
		tree := q.wfOne(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id) SELECT count(*) AS count FROM tree`, lineage["root_id"])
		if num(tree, "count") >= 1000 {
			fail(422, "Workflow child count limit exceeded")
		}
		if num(lineage, "depth") >= 16 {
			fail(422, "Workflow child depth limit exceeded")
		}
	}
	if parent == nil {
		g = q.workflowNewRunPins(g)
	} else {
		g = q.workflowPin(g)
	}
	input = workflowClone(input)
	input["timezone"] = q.now().Location().String()
	input["automation_rules"] = M{"outgoing_mail_to_drafts": q.outgoingMailDraftOnly()}
	validateWorkflowEnvelope(input)
	if _, ok := g.node(entry); !ok {
		fail(422, "Unknown start node")
	}
	id := newID()
	q.wfExec(`INSERT INTO wf_runs(id,definition_id,version,graph,input,output,mode,sandbox_schema,root_schema,event_key,object_type,object_id,parent_id,start_node) VALUES($1,$2,$3,$4,$5,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT(definition_id,event_key,mode) DO NOTHING`, id, def["id"], def["published_version"], workflowJSON(g), workflowJSON(input), mode, sandbox, q.workflowRoot, key, kind, objectID, parent, entry)
	run := q.wfOne(`SELECT * FROM wf_runs WHERE definition_id=$1 AND event_key=$2 AND mode=$3`, def["id"], key, mode)
	if run["id"] != id {
		return run
	}
	for _, node := range g.Nodes {
		state := "BLOCKED"
		if node.ID == entry {
			state = "PENDING"
		} else if node.Type == "core.trigger" {
			state = "SKIPPED"
		}
		q.wfExec(`INSERT INTO wf_steps(id,run_id,node_id,state,input) VALUES($1,$2,$3,$4,$5)`, newID(), id, node.ID, state, workflowJSON(input))
	}
	q.wfHistory(id, nil, entry, "started", M{"mode": mode, "version": def["published_version"], "object_type": kind, "object_id": objectID})
	if parent == nil && mode == "live" && q.r != nil && (strings.HasPrefix(q.r.Pattern, "POST /api/v1/workflow-actions/") || strings.HasPrefix(q.r.Pattern, "POST /api/v1/admin/workflow-runs/")) {
		q.grantSystemDiagnostics("run:" + id)
	}
	return run
}
func (q *request) workflowDefinition(id string) M {
	return q.wfOne(`SELECT d.*,v.graph FROM wf_definitions d JOIN wf_versions v ON v.definition_id=d.id AND v.version=d.published_version WHERE d.id=$1`, id)
}
func (q *request) workflowEmit(kind string, object M) {
	q.workflowSeed()
	mode, sandbox := "live", ""
	var parent any
	if q.workflowRun != nil {
		mode = str(q.workflowRun, "mode")
		sandbox = str(q.workflowRun, "sandbox_schema")
		parent = q.workflowRun["id"]
	}
	env := M{"date": object["created_at"], "source": M{"id": "application", "kind": kind, "object_id": object["id"]}, "sender": nil, "participants": []any{}, "title": str(object, "title"), "original": workflowClone(object), "context": M{}}
	if kind == "task.created" {
		obj(env, "context")["task"] = workflowClone(object)
	} else if kind == "assignment.created" {
		obj(env, "context")["assignment"] = workflowClone(object)
	}
	sourceID := str(object, "source_id")
	if sourceID == "" {
		sourceID = "application"
	}
	obj(env, "source")["id"] = sourceID
	obj(env, "source")["object_type"] = workflowObjectType(kind)
	for _, binding := range q.workflowBindings(kind, sourceID) {
		q.workflowStart(binding.definition, binding.graph, binding.node.ID, env, kind+":"+str(object, "id"), mode, strings.TrimSuffix(kind, ".created"), str(object, "id"), sandbox, parent)
	}

}
func (q *request) workflowStartEvent(event M) string {
	if event["event_type"] == "message" {
		return ""
	}
	q.workflowSeed()
	if validUUID(str(event, "wf_run_id")) {
		r := q.wfRows(`SELECT * FROM wf_runs WHERE definition_id IN (SELECT id FROM wf_definitions WHERE deleted_at IS NULL) AND object_type='event' AND object_id=$2 AND event_key=(SELECT event_key FROM wf_runs WHERE id=$1) AND state NOT IN ('COMPLETED','CANCELLED','REJECTED') ORDER BY created_at,id`, event["wf_run_id"], event["id"])
		if len(r) > 0 {
			q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE run_id=$1 AND state='RETRY'`, r[0]["id"])
			return str(r[0], "id")
		}
	}
	bindings := q.workflowBindings(str(event, "event_type"), str(event, "source_id"))
	if len(bindings) == 0 {
		q.exec(`UPDATE communication_events SET analysis_state='PENDING',analysis_error='Нет активного workflow для события',next_analysis_at=now()+interval '30 seconds' WHERE id=$1`, event["id"])
		return ""
	}
	env := workflowEventEnvelope(event)
	primary := ""
	key := "event:" + str(event, "id") + ":" + newID()
	for _, binding := range bindings {
		run := q.workflowStart(binding.definition, binding.graph, binding.node.ID, env, key, "live", "event", str(event, "id"), "", nil)
		if primary == "" {
			primary = str(run, "id")
		}
	}
	q.exec("UPDATE communication_events SET wf_run_id=$2 WHERE id=$1", event["id"], primary)
	return primary

}
func workflowTerminal(state string) bool {
	return state == "COMPLETED" || state == "SKIPPED" || state == "CANCELLED"
}
func workflowSelected(g workflowGraph, step M, target string) bool {
	var ports []int
	for _, v := range intArray(step["selected_outputs"]) {
		ports = append(ports, v)
	}
	for _, p := range ports {
		if p >= len(g.ports(str(step, "node_id"))) {
			continue
		}
		for _, c := range g.ports(str(step, "node_id"))[p] {
			if c.Node == target {
				return true
			}
		}
	}
	return false
}
func intArray(v any) []int { var a []int; check(json.Unmarshal(workflowJSON(v), &a)); return a }
func (q *request) workflowAdvance(run M) {
	g := workflowDecode(run["graph"])
	for iteration := 0; iteration < len(g.Nodes)+1; iteration++ {
		steps := q.wfRows(`SELECT * FROM wf_steps WHERE run_id=$1 ORDER BY created_at,node_id`, run["id"])
		byID := map[string]M{}
		for _, s := range steps {
			byID[str(s, "node_id")] = s
		}
		changed := false
		for _, n := range g.Nodes {
			step := byID[n.ID]
			if step["state"] != "BLOCKED" {
				continue
			}
			incoming := g.incoming(n.ID)
			ready := len(incoming) > 0
			active := []M{}
			for _, id := range incoming {
				prev := byID[id]
				if !workflowTerminal(str(prev, "state")) {
					ready = false
					break
				}
				if prev["state"] == "COMPLETED" && workflowSelected(g, prev, n.ID) {
					active = append(active, prev)
				}
			}
			if !ready {
				continue
			}
			changed = true
			if len(active) == 0 {
				q.wfExec(`UPDATE wf_steps SET state='SKIPPED',updated_at=now() WHERE id=$1`, step["id"])
				q.wfHistory(run["id"], step["id"], n.ID, "skipped", M{})
				continue
			}
			input := workflowClone(obj(active[0], "output"))
			if len(active) > 1 {
				input = q.workflowMerge(run, g, byID, active, n)
				if input == nil {
					continue
				}
			}
			q.wfExec(`UPDATE wf_steps SET state='PENDING',input=$2,updated_at=now() WHERE id=$1`, step["id"], workflowJSON(input))
			for _, prev := range active {
				q.wfHistory(run["id"], step["id"], n.ID, "transition", M{"from": prev["node_id"], "to": n.ID, "outputs": prev["selected_outputs"]})
			}
		}
		if !changed {
			break
		}
	}
	q.workflowRunState(run)
}
func (q *request) workflowMerge(run M, g workflowGraph, steps map[string]M, inputs []M, n workflowNode) M {
	// Find the closest common completed ancestor as the three-way merge base.
	var ancestors func(string, map[string]bool)
	ancestors = func(id string, set map[string]bool) {
		if set[id] {
			return
		}
		set[id] = true
		for _, p := range g.incoming(id) {
			ancestors(p, set)
		}
	}
	common := map[string]int{}
	for _, s := range inputs {
		set := map[string]bool{}
		ancestors(str(s, "node_id"), set)
		for id := range set {
			common[id]++
		}
	}
	base := obj(run, "input")
	best := -1
	for id, count := range common {
		if count != len(inputs) || steps[id]["state"] != "COMPLETED" {
			continue
		}
		set := map[string]bool{}
		ancestors(id, set)
		if len(set) > best {
			best = len(set)
			base = obj(steps[id], "output")
		}
	}
	out := workflowClone(base)
	written := map[string]any{}
	for _, s := range inputs {
		for _, diff := range workflowDiff(base, obj(s, "output")) {
			path := str(diff, "path")
			for previous, old := range written {
				overlap := previous == path || strings.HasPrefix(previous, path+"/") || strings.HasPrefix(path, previous+"/")
				same := previous == path && string(workflowJSON(old)) == string(workflowJSON(M{"op": diff["op"], "value": diff["after"]}))
				if overlap && !same && str(n.Parameters, "conflict") != "last" {
					q.wfExec(`UPDATE wf_steps SET state='FAILED',error='Context merge conflict',updated_at=now() WHERE run_id=$1 AND node_id=$2`, run["id"], n.ID)
					q.wfHistory(run["id"], steps[n.ID]["id"], n.ID, "merge_conflict", M{"path": path, "other_path": previous, "left": old, "right": diff["after"]})
					return nil
				}
			}
			written[path] = M{"op": diff["op"], "value": diff["after"]}
			workflowPointerSet(out, path, diff["after"], str(diff, "op") == "remove")
		}
	}
	return out
}
func workflowPointerSet(out M, path string, value any, remove bool) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	m := out
	for _, p := range parts[:len(parts)-1] {
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		next := obj(m, p)
		if next == nil {
			next = M{}
			m[p] = next
		}
		m = next
	}
	p := strings.ReplaceAll(strings.ReplaceAll(parts[len(parts)-1], "~1", "/"), "~0", "~")
	if remove {
		delete(m, p)
	} else {
		m[p] = value
	}
}
func (q *request) workflowRunState(run M) {
	counts := q.wfOne(`SELECT count(*) FILTER(WHERE state IN ('PENDING','RETRY','RUNNING')) AS ready,count(*) FILTER(WHERE state='FAILED') AS failed,count(*) FILTER(WHERE state='WAITING_REVIEW') AS review,count(*) FILTER(WHERE state LIKE 'WAITING_%') AS waiting,count(*) FILTER(WHERE state='BLOCKED') AS blocked FROM wf_steps WHERE run_id=$1`, run["id"])
	state := "RUNNING"
	if num(counts, "failed") > 0 {
		state = "FAILED"
	} else if num(counts, "ready") == 0 {
		if num(counts, "review") > 0 {
			state = "WAITING_REVIEW"
		} else if num(counts, "waiting") > 0 {
			state = "WAITING"
		} else if num(counts, "blocked") > 0 {
			state = "FAILED"
		} else {
			state = "COMPLETED"
		}
	}
	q.wfExec(`UPDATE wf_runs SET state=$2,updated_at=now() WHERE id=$1 AND state NOT IN ('CANCELLED','REJECTED')`, run["id"], state)
	// A finished child or a new review question resumes its waiting parent
	// immediately; the parent's periodic poll remains only a fallback.
	if parent := str(run, "parent_id"); validUUID(parent) && state != "RUNNING" && state != "WAITING" {
		q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE run_id=$1 AND state='WAITING_CHILDREN' AND next_at>now()`, parent)
		q.wfExec("SELECT pg_notify('improver_processing_wake','')")
	}
}
func (s *Server) processWorkflowStep(ctx context.Context, runID string) bool {
	var step, run M
	var token string
	worked, err := s.job(ctx, func(q *request) bool {
		paused := q.processingPaused()
		q.workflowSeed()
		// Upgrade abandoned legacy claims without stealing an execution whose
		// transaction still owns the row. Do not extend already bounded leases.
		lane := workflowQueuePredicate(ctx, "r")
		q.wfExec(`UPDATE wf_steps SET lease_until=now()+$3::int*interval '1 second'
 WHERE id IN (SELECT s.id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE `+lane+` AND ($1='' OR r.id::text=$1) AND (NOT $2::boolean OR r.object_type='chat')
 AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') AND r.state NOT IN ('COMPLETED','REJECTED','CANCELLED','FAILED') AND s.state='RUNNING'
 AND (s.lease_until IS NULL OR s.lease_until>now()+$3::int*interval '1 second')
 FOR UPDATE OF r,s SKIP LOCKED)`, runID, paused, int(workflowStepClaimLease/time.Second))
		q.wfExec(`UPDATE wf_steps SET state='WAITING_EFFECT',error='Исход внешнего действия неизвестен; требуется сверка',updated_at=now() WHERE state='WAITING_PLUGIN' AND lease_until<now() AND operation->>'side_effects'='true' AND coalesce(operation->>'idempotent','false')<>'true' AND run_id IN(SELECT r.id FROM wf_runs r WHERE `+lane+` AND (NOT $1::boolean OR r.object_type='chat'))`, paused)
		q.wfExec(`UPDATE wf_steps SET state='PENDING',updated_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN') AND next_at<=now() AND run_id IN(SELECT r.id FROM wf_runs r WHERE `+lane+` AND (NOT $1::boolean OR r.object_type='chat'))`, paused)
		rows := q.wfRows(`SELECT s.* FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE `+lane+` AND ($1='' OR r.id::text=$1) AND (NOT $2::boolean OR r.object_type='chat') AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') AND r.state NOT IN ('COMPLETED','REJECTED','CANCELLED','FAILED') AND ((s.state IN ('PENDING','RETRY') AND s.next_at<=now()) OR (s.state='RUNNING' AND s.lease_until<now())) ORDER BY (r.object_type='chat') DESC,s.next_at,s.created_at FOR UPDATE OF s SKIP LOCKED LIMIT 1`, runID, paused)
		if len(rows) == 0 {
			return false
		}
		step = rows[0]
		run = q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, step["run_id"])
		token = newID()
		q.wfExec(`UPDATE wf_steps SET state='RUNNING',lease_token=$2,lease_until=now()+$3::int*interval '1 second',attempts=attempts+1,updated_at=now() WHERE id=$1`, step["id"], token, int(workflowStepClaimLease/time.Second))
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "running", M{"attempt": num(step, "attempts") + 1})
		return true
	})
	if err != nil || !worked {
		if err != nil && ctx.Err() == nil {
			slog.Warn("workflow claim could not be completed", "error_type", fmt.Sprintf("%T", err))
		}
		return false
	}
	executionCtx := ctx
	if run["object_type"] == "chat" && run["mode"] == "live" {
		var stop context.CancelFunc
		executionCtx, stop = s.chatCancellationContext(ctx, str(run, "object_id"))
		defer stop()
	}
	_, err = s.job(executionCtx, func(q *request) bool {
		q.workflowRoot = str(run, "root_schema")
		q.workflowRun = run
		locked := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, run["id"])
		current := q.wfOne(`SELECT * FROM wf_steps WHERE id=$1 AND lease_token=$2 AND state='RUNNING' FOR UPDATE`, step["id"], token)
		if locked["state"] == "CANCELLED" || locked["state"] == "REJECTED" {
			return false
		}
		node, _ := workflowDecode(run["graph"]).node(str(step, "node_id"))
		if run["mode"] == "live" && run["object_type"] == "thread_topics" &&
			(node.Type == "builtin.thread.analyze" || node.Type == "builtin.thread.save") &&
			!boolean(q.one("SELECT pg_try_advisory_xact_lock(hashtextextended($1,0)) AS acquired", "thread-topics:"+str(run, "object_id")), "acquired") {
			// Already persisted overlapping workflows must also share the resource.
			// Waiting for the other snapshot does not consume a model attempt.
			q.wfExec(`UPDATE wf_steps SET state='RETRY',attempts=greatest(attempts-1,0),lease_token=NULL,lease_until=NULL,
 next_at=now()+interval '10 seconds',updated_at=now() WHERE id=$1 AND lease_token=$2`, step["id"], token)
			return false
		}
		env := workflowClone(obj(current, "input"))
		restore := q.workflowExecutionScope(run)
		defer restore()
		state, ports := q.workflowExecuteNode(node, env, current, run)
		restore()
		validateWorkflowEnvelope(env)
		q.wfExec(`UPDATE wf_steps SET state=$2,output=$3,selected_outputs=$4,error='',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1 AND lease_token=$5`, step["id"], state, workflowJSON(env), workflowJSON(ports), token)
		q.wfHistory(run["id"], step["id"], node.ID, strings.ToLower(state), M{"input": current["input"], "output": env, "changes": workflowDiff(obj(current, "input"), env), "outputs": ports})
		q.wfExec(`UPDATE wf_runs SET output=$2,updated_at=now() WHERE id=$1`, run["id"], workflowJSON(env))
		if state == "COMPLETED" {
			q.workflowAdvance(run)
		} else {
			q.workflowRunState(run)
		}
		return true
	})
	if err != nil {
		detail := "Ошибка выполнения шага"
		var ae apiError
		var lf *llmFailure
		terminal := false
		if errors.As(err, &ae) {
			detail = ae.Detail
			terminal = ae.Status < 500
		}
		if errors.As(err, &lf) {
			detail = lf.Error()
			terminal = lf.terminal
		}
		_, markErr := s.job(context.WithoutCancel(ctx), func(q *request) bool {
			if run["object_type"] == "chat" && run["mode"] == "live" && len(q.rows(`SELECT id FROM chat_requests WHERE id=$1 AND control_state='CANCELLED'`, run["object_id"])) > 0 {
				q.workflowCancel(run, true)
				return false
			}
			threadTopics := run["mode"] == "live" && run["object_type"] == "thread_topics"
			if threadTopics {
				q.wfExec("SELECT id FROM wf_runs WHERE id=$1 FOR UPDATE", run["id"])
			}
			// A delayed former claimant may find that recovery already assigned
			// another token. It must not fail that execution or its domain object.
			if len(q.wfRows(`SELECT id FROM wf_steps WHERE id=$1 AND lease_token=$2 AND state='RUNNING' FOR UPDATE`, step["id"], token)) == 0 {
				return false
			}
			if threadTopics {
				thread := obj(obj(run, "input"), "original")
				q.exec("SELECT id FROM conversation_threads WHERE id=$1 FOR UPDATE", run["object_id"])
				if !q.threadTopicsCurrent(thread) {
					q.retireThreadTopicsWorkflow(run, thread)
					return true
				}
			}

			node, _ := workflowDecode(run["graph"]).node(str(step, "node_id"))
			limit := 3
			if v := num(workflowNodeOptions(node), "max_attempts"); v >= 1 && v <= 8 {
				limit = int(v)
			}
			if !terminal && chatModelUnavailable(run, err) {
				attempt := int(num(step, "attempts")) + 1
				wait, delay, expired := chatModelWaitNext(obj(step, "operation"), attempt, time.Now())
				// The wait does not consume the failure budget of the turn.
				patch := M{"retry_base": attempt, "model_wait": wait}
				if expired {
					// Paused steps are not claimed; resume must run immediately.
					patch, delay = M{"retry_base": attempt}, 0
				}
				q.wfExec(`UPDATE wf_steps SET state=$2,error=$3,lease_token=NULL,lease_until=NULL,next_at=now()+$5::int*interval '1 second',operation=(COALESCE(operation,'{}'::jsonb)-'model_wait')||$6::jsonb,updated_at=now() WHERE id=$1 AND lease_token=$4`, step["id"], "RETRY", detail, token, int(delay/time.Second), workflowJSON(patch))
				q.wfHistory(run["id"], step["id"], str(step, "node_id"), "error", M{"message": detail, "state": "RETRY", "model_wait": wait, "paused": expired})
				q.workflowRunState(run)
				q.chatModelWaitNotice(run, detail, delay, expired)
				return true
			}
			state := "RETRY"
			if terminal || int(num(step, "attempts"))+1 >= limit+int(num(obj(step, "operation"), "retry_base")) {
				state = "FAILED"
			}
			q.wfExec(`UPDATE wf_steps SET state=$2,error=$3,lease_token=NULL,lease_until=NULL,next_at=now()+interval '10 seconds',updated_at=now() WHERE id=$1 AND lease_token=$4`, step["id"], state, detail, token)
			handled := false
			if state == "FAILED" && (str(workflowNodeOptions(node), "on_error") == "branch" || (str(workflowNodeOptions(node), "on_error") == "continue" && boolean(workflowNodeOptions(node), "optional"))) {
				port := int(num(workflowNodeOptions(node), "error_output"))
				if str(workflowNodeOptions(node), "on_error") == "continue" {
					port = 0
				} else if workflowNodeOptions(node)["error_output"] == nil {
					port = max(1, len(stringsArray(node.Component["outputs"])))
				}
				g := workflowDecode(run["graph"])
				if port >= 0 && port < len(g.ports(node.ID)) && len(g.ports(node.ID)[port]) > 0 {
					output := workflowClone(obj(step, "input"))
					obj(output, "context")["error"] = M{"node_id": node.ID, "message": detail, "attempts": num(step, "attempts") + 1}
					q.wfExec(`UPDATE wf_steps SET state='COMPLETED',output=$2,selected_outputs=$3 WHERE id=$1`, step["id"], workflowJSON(output), workflowJSON([]int{port}))
					q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
					q.wfHistory(run["id"], step["id"], node.ID, "error_handled", M{"output": output, "changes": workflowDiff(obj(step, "input"), output), "output_port": port})
					q.workflowAdvance(run)
					handled = true
				}
			}
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "error", M{"message": detail, "state": state})
			q.workflowRunState(run)
			if !handled {
				q.workflowDomainFailure(run, state, detail, num(step, "attempts")+1)
				var knowledgeFailure *documentKnowledgeFailure
				if errors.As(err, &knowledgeFailure) && run["mode"] == "live" && run["object_type"] == "document_index" {
					q.exec("UPDATE rag_documents SET metadata=jsonb_set(metadata,'{knowledge_diagnostic}',$2::jsonb) WHERE id=$1 AND version=$3", run["object_id"], workflowJSON(knowledgeFailure.diagnostic), knowledgeFailure.diagnostic["version"])
				}
			}

			return true
		})
		if markErr != nil {
			slog.Error("cannot save workflow step failure")
		}
	}
	s.refreshWorkflowEventState(ctx, run)
	return true
}
func (s *Server) drainWorkflow(ctx context.Context, id string) {
	for i := 0; i < 256 && ctx.Err() == nil; i++ {
		if !s.processWorkflowStep(ctx, id) {
			return
		}
	}
}
func (q *request) workflowExecutionScope(run M) func() {
	if run["mode"] != "simulation" {
		return func() {}
	}
	schema := str(run, "sandbox_schema")
	if !strings.HasPrefix(schema, "wf_sim_") {
		fail(409, "Simulation sandbox unavailable")
	}
	previous := q.server
	previousNotifications := q.notifications
	previousHistory := q.historicalNotifications
	q.notifications = nil
	pool := must(newWorkflowSandboxPool(q.Context, q.server, schema))
	q.server = New(pool, previous.Config, previous.Version)
	q.exec("SET LOCAL search_path TO " + store.Quote(schema) + ",public")
	restored := false
	return func() {
		if restored {
			return
		}
		restored = true
		q.enqueueNotifications()
		q.notifications = previousNotifications
		q.historicalNotifications = previousHistory
		q.exec("SET LOCAL search_path TO " + store.Quote(str(run, "root_schema")) + ",public")
		q.server = previous
		pool.Close()
	}
}

func (s *Server) workflowExecutor(ctx context.Context) {
	chat, err := s.newChatProcessor(ctx)
	if err != nil {
		slog.Error("cannot initialize dedicated chat workflow queue")
		return
	}
	defer chat.Pool.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	listening := chat.processingWake.snapshot()
	go chat.listenProcessingWake(ctx)
	select {
	case <-listening:
	case <-ctx.Done():
		return
	}
	go chat.maintainLLMRecent(ctx)
	s.workflowExecutorWithChat(ctx, chat)
}

func (s *Server) workflowExecutorWithChat(ctx context.Context, chat *Server) {
	var wg sync.WaitGroup
	start := func(owner *Server, lane workflowQueue, index int, process func(context.Context) bool) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := withWorkflowQueue(ctx, lane)
			for ctx.Err() == nil {
				wake := owner.processingWake.snapshot()
				worked := s.runWorkerCall(ctx, fmt.Sprintf("workflow-%s-%d", lane, index), process)
				if worked {
					continue
				}
				delay := owner.workflowNextWake(ctx)
				select {
				case <-ctx.Done():
					return
				case <-wake:
				case <-time.After(delay):
				}
			}
		}()
	}
	for index, process := range []func(context.Context) bool{func(c context.Context) bool { return s.processWorkflowStep(c, "") }, func(c context.Context) bool { return s.processWorkflowStep(c, "") }, s.dispatchWorkflowMail, s.dispatchWorkflowCalendar, s.dispatchMCPTools, s.refreshWorkflowEventStates} {
		start(s, backgroundWorkflowQueue, index, process)
	}
	for index, process := range []func(context.Context) bool{func(c context.Context) bool { return chat.processWorkflowStep(c, "") }, func(c context.Context) bool { return chat.processWorkflowStep(c, "") }, chat.dispatchWorkflowMail, chat.dispatchWorkflowCalendar, chat.dispatchMCPTools} {
		start(chat, chatWorkflowQueue, index, process)
	}
	wg.Wait()
}
