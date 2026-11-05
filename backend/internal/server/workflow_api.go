package server

import (
	"github.com/mumg/ai_secretary/backend/internal/store"
)

func (q *request) workflowInput(kind, id string) M {
	var row, event M
	switch kind {
	case "merge_request":
		event = q.get("communication_events", id)
		if obj(obj(event, "raw_headers"), "External-Task")["object_type"] != "merge_request" {
			fail(422, "Объект не является MR")
		}
		if rows := q.wfRows(`SELECT input FROM wf_runs WHERE object_type='merge_request' AND input->'context'->>'source_event_id'=$1 ORDER BY created_at DESC LIMIT 1`, id); len(rows) > 0 {
			return workflowClone(obj(rows[0], "input"))
		}
		return workflowEventEnvelope(event)
	case "event", "email", "message":
		return workflowEventEnvelope(q.get("communication_events", id))
	case "result", "meeting_result":
		row = q.get("meeting_results", id)
		if row["source_event_id"] != nil {
			event = q.get("communication_events", row["source_event_id"])
		}
	case "meeting":
		row = q.get("meetings", id)
	case "task":
		row = q.get("tasks", id)
	case "assignment":
		row = q.get("delegations", id)
	case "document":
		row = q.one("SELECT * FROM rag_documents WHERE id=$1", id)
	case "thread":
		row = q.get("conversation_threads", id)
	default:
		fail(422, "Unsupported workflow input type")
	}
	participants := workflowParticipants(row["participants"])
	c := M{}
	if event != nil {
		c["event"] = event
	}
	if kind == "result" || kind == "meeting_result" {
		c["meeting_mail"] = q.workflowResultMailContext(row)
	}
	return M{"date": row["created_at"], "source": M{"id": "application", "kind": kind, "object_id": id, "revision": row["updated_at"]}, "sender": nil, "participants": participants, "title": str(row, "title"), "original": workflowClone(row), "context": c}
}
func (q *request) workflowRunDetails(id string) M {
	run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, id)
	run["steps"] = q.wfRows(`SELECT * FROM wf_steps WHERE run_id=$1 ORDER BY created_at,node_id`, id)
	run["history"] = q.wfRows(`SELECT * FROM wf_history WHERE run_id=$1 ORDER BY id`, id)
	run["reviews"] = q.wfRows(`SELECT * FROM wf_reviews WHERE run_id=$1 ORDER BY created_at`, id)
	run["children"] = q.wfRows(`SELECT id,definition_id,mode,state,object_type,object_id,created_at FROM wf_runs WHERE parent_id=$1 ORDER BY created_at`, id)
	delete(run, "sandbox_schema")
	delete(run, "root_schema")
	return run
}
func (s *Server) workflowRoutes() {
	s.toolCatalogRoutes()
	s.skillRoutes()
	s.workflowPromptRoutes()
	s.workflowUpdateRoutes()
	s.workflowDeleteRoutes()
	s.route("GET /api/v1/admin/workflows", true, func(q *request) any {
		q.workflowSeed()
		items := q.wfRows(`SELECT d.*, (SELECT count(*) FROM wf_runs r WHERE r.definition_id=d.id AND r.mode='live' AND r.state NOT IN ('COMPLETED','REJECTED','CANCELLED','FAILED')) AS active_runs FROM wf_definitions d WHERE d.deleted_at IS NULL AND d.id<>'builtin.optional_mr' AND (d.owner_plugin_id IS NULL OR EXISTS(SELECT 1 FROM plugin_installations p WHERE p.id=d.owner_plugin_id)) ORDER BY builtin DESC,name,id`)
		for _, d := range items {
			delete(d, "upstream_base")
			if pending := obj(d, "pending_update"); len(pending) > 0 {
				d["pending_update"] = pick(pending, "id", "version")
			}
		}
		return M{"items": items}
	})
	s.route("GET /api/v1/admin/workflow-components", false, func(q *request) any {
		return M{"items": q.workflowCatalog(), "optional_targets": q.workflowOptionalChoices()}
	})
	s.route("POST /api/v1/admin/workflows", true, func(q *request) any {
		b := q.body()
		textField(b, "name", 1, 200, true)
		id := newID()
		g := workflowLinear([]string{"core.trigger", "core.finish"})
		q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft) VALUES($1,$2,$3,$4)`, id, b["name"], str(b, "description"), workflowJSON(g))
		q.status = 201
		return q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, id)
	})
	s.route("GET /api/v1/admin/workflows/{workflow}", true, func(q *request) any {
		q.workflowSeed()
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, q.r.PathValue("workflow"))
		d["draft"] = workflowMap(workflowActionEditorGraph(workflowDecode(d["draft"])))
		d["versions"] = q.wfRows(`SELECT version,created_at FROM wf_versions WHERE definition_id=$1 ORDER BY version DESC`, d["id"])
		d["runs"] = q.wfRows(`SELECT id,mode,state,error,version,object_type,object_id,created_at,updated_at FROM wf_runs WHERE definition_id=$1 ORDER BY created_at DESC LIMIT 50`, d["id"])
		return q.workflowDefinitionUpdateRead(d)
	})
	s.route("PUT /api/v1/admin/workflows/{workflow}", true, func(q *request) any {
		b := q.body()
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1 FOR UPDATE`, q.r.PathValue("workflow"))
		workflowRequireEditable(d)
		if num(b, "revision") != num(d, "draft_revision") {
			fail(409, "Workflow was changed in another window")
		}
		textField(b, "name", 1, 200, true)
		g := workflowActionEditorGraph(workflowDecode(b["graph"]))
		if len(workflowJSON(g)) > 2<<20 {
			fail(422, "Workflow too large")
		}
		enabled := boolean(d, "enabled")
		if _, ok := b["enabled"]; ok {
			enabled = boolean(b, "enabled")
		}
		if boolean(d, "fallback") && !enabled {
			fail(422, "Базовый процесс нельзя отключить")
		}
		if enabled && !boolean(d, "enabled") && num(d, "published_version") > 0 {
			q.workflowCheckBindings(str(d, "id"), workflowDecode(q.workflowDefinition(str(d, "id"))["graph"]))
		}
		q.wfExec(`UPDATE wf_definitions SET name=$2,description=$3,draft=$4,draft_revision=draft_revision+1,enabled=$5,updated_at=now() WHERE id=$1`, d["id"], b["name"], str(b, "description"), workflowJSON(g), enabled)
		return q.workflowDefinitionUpdateRead(q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, d["id"]))
	})
	s.route("POST /api/v1/admin/workflows/{workflow}/publish", true, func(q *request) any {
		b := q.body()
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1 FOR UPDATE`, q.r.PathValue("workflow"))
		workflowRequireEditable(d)
		if num(b, "revision") != num(d, "draft_revision") {
			fail(409, "Workflow changed before publishing")
		}
		g := workflowActionEditorGraph(workflowDecode(d["draft"]))
		q.validateWorkflow(g)
		q.workflowCheckBindings(str(d, "id"), g)
		if num(d, "published_version") > 0 {
			current := q.workflowDefinition(str(d, "id"))
			if hash(workflowMergeGraph(workflowDecode(current["graph"]))) == hash(workflowMergeGraph(g)) {
				return M{"version": d["published_version"]}
			}
		}
		g = q.workflowPin(g)
		version := int(num(d, "published_version")) + 1
		q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,$2,$3)`, d["id"], version, workflowJSON(g))
		q.wfExec(`UPDATE wf_definitions SET published_version=$2,updated_at=now() WHERE id=$1`, d["id"], version)
		return M{"version": version}
	})
	s.route("GET /api/v1/admin/workflow-inputs", false, func(q *request) any {
		query := clean(q.r.URL.Query().Get("q"))
		if len([]rune(query)) > 200 {
			fail(422, "Query too long")
		}
		kind := q.r.URL.Query().Get("type")
		return M{"items": q.rows(`SELECT * FROM (
   SELECT id,CASE WHEN raw_headers->'External-Task'->>'object_type'='merge_request' THEN 'merge_request' ELSE 'event' END AS object_type,subject AS title,occurred_at AS date,CASE WHEN raw_headers->'External-Task'->>'object_type'='merge_request' THEN 'merge_request' ELSE event_type END AS subtype FROM communication_events
   UNION ALL SELECT id,'result',title,created_at,'meeting_result' FROM meeting_results
   UNION ALL SELECT id,'meeting',title,starts_at,'meeting' FROM meetings WHERE NOT(id=ANY($3::uuid[]))
   UNION ALL SELECT id,'task',title,created_at,'task' FROM tasks
   UNION ALL SELECT id,'assignment',title,created_at,'assignment' FROM delegations
   UNION ALL SELECT id,'document',title,updated_at,'document' FROM rag_documents
   UNION ALL SELECT id,'thread',title,updated_at,'thread' FROM conversation_threads
  ) objects WHERE ($1='' OR strpos(lower(coalesce(title,'')),lower($1))>0) AND ($2='' OR object_type=$2 OR subtype=$2) ORDER BY date DESC,id LIMIT 50`, query, kind, q.hiddenCalendarMeetingIDs())}
	})
	s.route("POST /api/v1/admin/workflows/{workflow}/simulate", true, func(q *request) any {
		b := q.body()
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, q.r.PathValue("workflow"))
		g := workflowDecode(d["draft"])
		if b["graph"] != nil {
			g = workflowDecode(b["graph"])
		}
		q.validateWorkflow(g)
		entry := str(b, "start_node")
		if entry == "" {
			for _, n := range g.Nodes {
				if n.Type == "core.trigger" {
					entry = n.ID
					break
				}
			}
		}
		kind, id := str(b, "object_type"), str(b, "object_id")
		if !validUUID(id) {
			fail(422, "Select an input object")
		}
		key := str(b, "request_id")
		if !validUUID(key) {
			key = newID()
		}
		existing := q.wfRows(`SELECT id,state FROM wf_runs WHERE definition_id=$1 AND event_key=$2 AND mode='simulation'`, d["id"], key)
		if len(existing) > 0 {
			q.status = 202
			return existing[0]
		}
		schema := q.workflowSandbox()
		q.exec("SET LOCAL search_path TO " + store.Quote(schema) + ",public")
		input := q.workflowInput(kind, id)
		q.exec("SET LOCAL search_path TO " + store.Quote(q.workflowRoot) + ",public")
		run := q.workflowStart(d, g, entry, input, key, "simulation", kind, id, schema, nil)
		q.wfExec(`INSERT INTO wf_sessions(id,definition_id,run_id,view) VALUES('settings',$1,$2,'{"debug":true}') ON CONFLICT(id) DO UPDATE SET definition_id=excluded.definition_id,run_id=excluded.run_id,view=excluded.view,updated_at=now()`, d["id"], run["id"])
		q.status = 202
		return M{"id": run["id"], "state": run["state"], "mode": "simulation"}
	})
	s.route("GET /api/v1/admin/workflow-runs/{id}", false, func(q *request) any { return q.workflowRunDetails(q.id("id")) })
	s.route("POST /api/v1/admin/workflow-runs/{id}/resume", true, func(q *request) any {
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, q.id("id"))
		if run["state"] == "CANCELLED" || run["state"] == "REJECTED" {
			fail(409, "Workflow already ended")
		}
		q.workflowResume(run)
		return M{"accepted": true}
	})
	s.route("POST /api/v1/admin/workflow-runs/{id}/cancel", true, func(q *request) any {
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, q.id("id"))
		if run["state"] == "COMPLETED" || run["state"] == "REJECTED" {
			fail(409, "Workflow already ended")
		}
		q.workflowCancel(run, boolean(q.body(), "include_children"))
		return M{"accepted": true}
	})
	s.route("GET /api/v1/admin/workflow-session", false, func(q *request) any {
		r := q.wfRows(`SELECT definition_id,run_id,view,updated_at FROM wf_sessions WHERE id='settings'`)
		if len(r) == 0 {
			return M{"definition_id": nil, "run_id": nil, "view": M{}}
		}
		return r[0]
	})
	s.route("PUT /api/v1/admin/workflow-session", true, func(q *request) any {
		b := q.body()
		if b["definition_id"] != nil {
			q.wfOne(`SELECT id FROM wf_definitions WHERE id=$1`, b["definition_id"])
		}
		if b["run_id"] != nil {
			q.wfOne(`SELECT id FROM wf_runs WHERE id=$1 AND definition_id=$2`, b["run_id"], b["definition_id"])
		}
		q.wfExec(`INSERT INTO wf_sessions(id,definition_id,run_id,view) VALUES('settings',$1,$2,$3) ON CONFLICT(id) DO UPDATE SET definition_id=excluded.definition_id,run_id=excluded.run_id,view=excluded.view,updated_at=now()`, b["definition_id"], b["run_id"], workflowJSON(obj(b, "view")))
		return M{"saved": true}
	})
	s.route("GET /api/v1/workflow-actions", true, func(q *request) any {
		q.workflowSeed()
		kind := q.r.URL.Query().Get("object_type")
		id := q.r.URL.Query().Get("object_id")
		if !validUUID(id) {
			fail(422, "Выберите объект для проверки применимости действий")
		}
		input := q.workflowInput(kind, id)
		env := q.workflowActionContext(input)
		items := []M{}
		for _, d := range q.wfRows(`SELECT d.id,d.name,v.graph FROM wf_definitions d JOIN wf_versions v ON v.definition_id=d.id AND v.version=d.published_version WHERE d.enabled AND d.deleted_at IS NULL AND (d.owner_plugin_id IS NULL OR EXISTS(SELECT 1 FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=d.owner_plugin_id AND p.enabled AND s.enabled AND NOT s.configuration_deleted)) ORDER BY d.id`) {
			for _, a := range workflowGraphActions(workflowDecode(d["graph"])) {
				if workflowActionSupports(a, kind, input) {
					applicable := workflowActionApplicable(a, env)
					if applicable || a["on_check_failure"] == "disable" {
						items = append(items, M{"workflow_id": d["id"], "id": a["id"], "label": a["label"], "primary": boolean(a, "primary"), "disabled": !applicable})
					}
				}
			}
		}
		response := M{"items": items, "revision": obj(input, "original")["updated_at"]}
		return response
	})
	s.route("POST /api/v1/workflow-actions/{workflow}/{action}", true, func(q *request) any {
		b := q.body()
		key := str(b, "request_id")
		if !validUUID(key) {
			fail(422, "Request ID required")
		}
		if previous := q.wfRows(`SELECT * FROM wf_runs WHERE definition_id=$1 AND event_key=$2 AND mode='live'`, q.r.PathValue("workflow"), "action:"+key); len(previous) > 0 {
			run := previous[0]
			if run["object_type"] != b["object_type"] || run["object_id"] != b["object_id"] || obj(obj(run, "input"), "source")["action_id"] != q.r.PathValue("action") {
				fail(409, "Request ID belongs to another action")
			}
			q.status = 202
			return M{"id": run["id"], "state": run["state"]}
		}
		workflowRequireEditable(q.wfOne(`SELECT deleted_at FROM wf_definitions WHERE id=$1 FOR SHARE`, q.r.PathValue("workflow")))
		d := q.workflowDefinition(q.r.PathValue("workflow"))
		workflowRequireEditable(d)
		if owner := str(d, "owner_plugin_id"); owner != "" && len(q.workflowProviderRows(`SELECT p.id FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1 AND p.enabled AND s.enabled AND NOT s.configuration_deleted`, owner)) == 0 {
			fail(409, "Плагин процесса недоступен")
		}
		if !boolean(d, "enabled") {
			fail(409, "Workflow disabled")
		}
		g := workflowDecode(d["graph"])
		var action M
		for _, a := range workflowGraphActions(g) {
			if a["id"] == q.r.PathValue("action") {
				action = a
			}
		}
		if action == nil {
			fail(404, "Action not found")
		}
		kind := str(b, "object_type")
		input := q.workflowInput(kind, str(b, "object_id"))
		if !workflowActionSupports(action, kind, input) || !workflowActionApplicable(action, q.workflowActionContext(input)) {
			fail(409, "Действие неприменимо к текущему состоянию объекта")
		}

		revision := obj(input, "original")["updated_at"]
		if string(workflowJSON(b["revision"])) != string(workflowJSON(revision)) {
			fail(409, "Object changed; refresh before starting")
		}
		input["date"] = workflowDate()
		input["sender"] = M{"id": "owner", "kind": "application_user"}
		input["source"] = M{"id": "application", "kind": "action", "action_id": action["id"], "object_type": kind, "object_id": b["object_id"], "revision": revision}
		run := q.workflowStart(d, g, str(action, "node"), input, "action:"+key, "live", kind, str(b, "object_id"), "", nil)
		q.status = 202
		return M{"id": run["id"], "state": run["state"]}
	})
}
