package server

import (
	"encoding/json"
	"strings"
)

func (q *request) workflowBody(permission string) (M, M) {
	plugin, raw := q.signedPlugin(permission)
	var body M
	limit := 4 << 20
	if permission == pluginWorkflowExecute && pluginBinary(plugin) {
		limit = 32 << 20 // Compatibility for existing base64 processors.
	}
	if len(raw) > limit || json.Unmarshal(raw, &body) != nil || body == nil {
		fail(422, "Invalid workflow request")
	}
	return plugin, body
}

func (q *request) workflowOwned(plugin, body M) M {
	if !validUUID(str(body, "run_id")) || !validUUID(str(body, "lease_token")) {
		fail(422, "Invalid workflow lease")
	}
	run := q.one(`SELECT r.* FROM workflow_runs r
 JOIN plugin_installations p ON p.id=r.source_plugin_id JOIN communication_sources s ON s.id=p.source_id
 WHERE r.id=$1 AND r.workflow_plugin_id=$2 AND r.workflow_digest=$4
 AND (NOT EXISTS(SELECT 1 FROM wf_runs g WHERE g.legacy_run_id=r.id) OR EXISTS(SELECT 1 FROM wf_runs g WHERE g.legacy_run_id=r.id AND g.state NOT IN ('CANCELLED','REJECTED','FAILED')))
 AND r.state='RUNNING' AND r.lease_token=$3 AND r.lease_until>now() AND p.enabled AND s.enabled
 FOR UPDATE OF r`, body["run_id"], plugin["id"], body["lease_token"], plugin["package_sha256"])
	q.pluginSourceReady(str(run, "source_plugin_id"))
	return run
}

func validWorkflowTool(operation string, args M) bool {
	for key := range args {
		if key != "path" && key != "query" && key != "page" {
			return false
		}
		if key == "page" {
			if _, ok := args[key].(float64); !ok {
				return false
			}
		} else if _, ok := args[key].(string); !ok {
			return false
		}
	}
	path := str(args, "path")
	if len(path) > 1024 || strings.HasPrefix(path, "/") || strings.Contains(path, "\\") || strings.ContainsRune(path, 0) {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == ".." {
			return false
		}
	}
	page := num(args, "page")
	if args["page"] != nil && (page < 1 || page > 100 || page != float64(int(page))) {
		return false
	}
	switch operation {
	case "read_file":
		return path != "" && len(args) == 1
	case "list_tree":
		return args["query"] == nil
	case "search_text":
		return len(str(args, "query")) > 0 && len(str(args, "query")) <= 200 && args["path"] == nil
	}
	return false
}

func (s *Server) pluginWorkflowRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/workflow:submit", true, func(q *request) any {
		plugin, b := q.workflowBody(pluginWorkflowSubmit)
		textField(b, "workflow_id", 1, 110, true)
		textField(b, "external_id", 1, 512, true)
		textField(b, "revision", 1, 128, true)
		input := obj(b, "input")
		if len(input) == 0 || len(must(json.Marshal(input))) > 3<<20 {
			fail(422, "Invalid workflow input")
		}
		if boolean(b, "optional") {
			return q.workflowSubmitOptionalMR(plugin, b)
		}
		w := q.one(`SELECT p.id,p.package_sha256,p.package_manifest FROM plugin_installations p
   JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1 AND p.enabled AND s.enabled
   AND p.package_manifest->>'kind'='workflow' AND p.permissions ? 'workflow.execute'`, b["workflow_id"])
		// Only a source that owns the task may request analysis of it.
		q.one(`SELECT id FROM communication_events WHERE source_id=$1 AND external_id=$2 AND event_type='external_task'`, plugin["source_id"], b["external_id"])
		q.exec(`UPDATE workflow_runs SET state='STALE',lease_token=NULL,updated_at=now()
   WHERE source_plugin_id=$1 AND external_id=$2 AND workflow_plugin_id=$3 AND revision<>$4 AND state IN ('PENDING','RUNNING','WAITING_REVIEW')`, plugin["id"], b["external_id"], w["id"], b["revision"])
		q.exec(`INSERT INTO workflow_runs(id,source_plugin_id,workflow_plugin_id,workflow_digest,external_id,revision,input)
   VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(source_plugin_id,workflow_plugin_id,external_id,revision) DO NOTHING`, newID(), plugin["id"], w["id"], w["package_sha256"], b["external_id"], b["revision"], must(json.Marshal(input)))
		legacy := q.one(`SELECT * FROM workflow_runs WHERE source_plugin_id=$1 AND workflow_plugin_id=$2 AND external_id=$3 AND revision=$4`, plugin["id"], w["id"], b["external_id"], b["revision"])
		q.workflowSeed()
		q.workflowBridgeMR(legacy)
		return q.one(`SELECT id,state,error,result FROM workflow_runs WHERE source_plugin_id=$1 AND workflow_plugin_id=$2 AND external_id=$3 AND revision=$4`, plugin["id"], w["id"], b["external_id"], b["revision"])
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:poll", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowSubmit)
		if !validUUID(str(b, "run_id")) {
			fail(422, "Invalid run ID")
		}
		if runs := q.wfRows(`SELECT * FROM wf_runs WHERE id=$1 AND object_type='merge_request' AND input->'source'->>'id'=$2`, b["run_id"], p["id"]); len(runs) > 0 {
			run := runs[0]
			result := M{"id": run["id"], "state": run["state"], "result": obj(obj(run, "output"), "context")["review"], "requests": []M{}}
			if run["state"] == "COMPLETED" && len(obj(obj(obj(run, "output"), "context"), "review")) == 0 {
				result["state"] = "SKIPPED"
			}
			if run["state"] == "CANCELLED" || run["state"] == "REJECTED" {
				result["state"] = "STALE"
			}
			if failures := q.wfRows(`SELECT error FROM wf_steps WHERE run_id=$1 AND state='FAILED' ORDER BY updated_at DESC LIMIT 1`, run["id"]); len(failures) > 0 {
				result["error"] = failures[0]["error"]
			}
			if run["legacy_run_id"] != nil {
				result["requests"] = q.rows(`SELECT d.id,d.operation,d.arguments FROM workflow_data_requests d JOIN workflow_runs r ON r.id=d.run_id WHERE r.id=$1 AND r.state='RUNNING' AND d.result IS NULL ORDER BY d.created_at LIMIT 32`, run["legacy_run_id"])
			}
			return result
		}
		r := q.one(`SELECT id,state,error,result FROM workflow_runs WHERE id=$1 AND source_plugin_id=$2`, b["run_id"], p["id"])
		r["requests"] = q.rows(`SELECT d.id,d.operation,d.arguments FROM workflow_data_requests d JOIN workflow_runs r ON r.id=d.run_id WHERE r.id=$1 AND r.state='RUNNING' AND d.result IS NULL ORDER BY d.created_at LIMIT 32`, b["run_id"])
		return r
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:data-complete", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowSubmit)
		if !validUUID(str(b, "id")) || len(obj(b, "result")) == 0 || len(must(json.Marshal(b["result"]))) > 256<<10 {
			fail(422, "Invalid data result")
		}
		r := q.one(`SELECT d.id,r.revision FROM workflow_data_requests d JOIN workflow_runs r ON r.id=d.run_id WHERE d.id=$1 AND r.source_plugin_id=$2 AND r.state='RUNNING' FOR UPDATE OF r,d`, b["id"], p["id"])
		result := obj(b, "result")
		if str(result, "revision") != str(r, "revision") {
			fail(409, "Context revision does not match the workflow")
		}
		if _, ok := result["complete"].(bool); !ok {
			fail(422, "Context completeness is required")
		}
		switch str(result, "status") {
		case "available":
		case "forbidden", "not_found", "unavailable", "too_large":
			if boolean(result, "complete") {
				fail(422, "Unavailable context cannot be complete")
			}
		default:
			fail(422, "Invalid context status")
		}
		result["source_id"], result["adapter_id"] = p["source_id"], p["adapter_id"]
		q.exec(`UPDATE workflow_data_requests SET result=$2 WHERE id=$1 AND result IS NULL`, r["id"], must(json.Marshal(result)))
		return M{"accepted": true}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:claim", true, func(q *request) any {
		p, _ := q.workflowBody(pluginWorkflowExecute)
		q.exec(`UPDATE workflow_runs SET state='FAILED',error='Workflow package changed; start a new revision of the review',updated_at=now() WHERE workflow_plugin_id=$1 AND workflow_digest<>$2 AND state IN ('PENDING','RUNNING','WAITING_REVIEW') AND (lease_until IS NULL OR lease_until<now())`, p["id"], p["package_sha256"])
		q.exec(`UPDATE workflow_runs SET state='FAILED',error='Workflow retry limit reached',lease_token=NULL,lease_until=NULL,updated_at=now()
 WHERE workflow_plugin_id=$1 AND state='RUNNING' AND lease_until<now() AND attempts>=3`, p["id"])
		rows := q.rows(`SELECT r.* FROM workflow_runs r JOIN plugin_installations p ON p.id=r.source_plugin_id JOIN communication_sources s ON s.id=p.source_id
   WHERE r.workflow_plugin_id=$1 AND r.workflow_digest=$2 AND p.enabled AND s.enabled AND r.next_at<=now()
   AND (p.adapter_id IS NULL OR EXISTS (SELECT 1 FROM plugin_installations a WHERE a.id=p.adapter_id AND a.enabled AND a.configuration_completed_at IS NOT NULL))
   AND (NOT EXISTS(SELECT 1 FROM wf_runs g WHERE g.legacy_run_id=r.id AND g.graph->'nodes' @> '[{"type":"core.optional"}]'::jsonb) OR EXISTS(SELECT 1 FROM wf_runs g JOIN wf_steps step ON step.run_id=g.id WHERE g.legacy_run_id=r.id AND g.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') AND step.operation->>'kind'='optional_mr' AND step.state IN ('WAITING_TIME','PENDING','RUNNING')))
   AND (r.state='PENDING' OR (r.state='RUNNING' AND r.lease_until<now())) ORDER BY r.created_at LIMIT 1 FOR UPDATE OF r SKIP LOCKED`, p["id"], p["package_sha256"])
		if len(rows) == 0 {
			return M{"run": nil}
		}
		r := rows[0]
		token := newID()
		q.exec(`UPDATE workflow_runs SET state='RUNNING',lease_token=$2,lease_until=now()+interval '10 minutes',attempts=attempts+1,updated_at=now() WHERE id=$1`, r["id"], token)
		r["lease_token"] = token
		r["reviews"] = q.rows(`SELECT * FROM review_items WHERE run_id=$1 ORDER BY created_at,id`, r["id"])
		return M{"run": r}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:save", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		r := q.workflowOwned(p, b)
		if len(must(json.Marshal(b["checkpoint"]))) > 1<<20 {
			fail(422, "Checkpoint too large")
		}
		q.exec(`UPDATE workflow_runs SET checkpoint=$2,lease_until=now()+interval '10 minutes',updated_at=now() WHERE id=$1`, r["id"], must(json.Marshal(obj(b, "checkpoint"))))
		return M{"saved": true}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:data", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		r := q.workflowOwned(p, b)
		textField(b, "step", 1, 80, true)
		if !validWorkflowTool(str(b, "operation"), obj(b, "arguments")) {
			fail(422, "Unsupported data operation")
		}
		// The repository and immutable revision come from the source snapshot, never from LM arguments.
		count := q.one(`SELECT count(*) AS n FROM workflow_data_requests WHERE run_id=$1`, r["id"])
		existing := q.rows(`SELECT * FROM workflow_data_requests WHERE run_id=$1 AND step=$2`, r["id"], b["step"])
		if len(existing) > 0 {
			if str(existing[0], "operation") != str(b, "operation") || hash(existing[0]["arguments"]) != hash(b["arguments"]) {
				fail(409, "Workflow step changed")
			}
			return existing[0]
		}
		if num(count, "n") >= 24 {
			fail(422, "Workflow data request limit reached")
		}
		id := newID()
		q.exec(`INSERT INTO workflow_data_requests(id,run_id,step,operation,arguments) VALUES($1,$2,$3,$4,$5)`, id, r["id"], b["step"], b["operation"], must(json.Marshal(b["arguments"])))
		return M{"id": id, "result": nil}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:complete", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		r := q.workflowOwned(p, b)
		if message := str(b, "error"); message != "" {
			state := "PENDING"
			if num(r, "attempts") >= 3 {
				state = "FAILED"
			}
			q.exec(`UPDATE workflow_runs SET state=$2,error=$3,lease_token=NULL,lease_until=NULL,next_at=now()+interval '30 seconds',updated_at=now() WHERE id=$1`, r["id"], state, bounded(message, 1000))
		} else {
			result := obj(b, "result")
			if len(result) == 0 || len(must(json.Marshal(result))) > 256<<10 {
				fail(422, "Invalid workflow result")
			}
			q.exec(`UPDATE workflow_runs SET state='COMPLETED',result=$2,error='',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1`, r["id"], must(json.Marshal(result)))
		}
		return M{"accepted": true}
	})
	s.route("GET /api/v1/admin/workflow-runs", false, func(q *request) any {
		return M{"items": q.rows(`SELECT id,source_plugin_id,workflow_plugin_id,external_id,revision,state,error,attempts,created_at,updated_at FROM workflow_runs ORDER BY created_at DESC LIMIT 100`)}
	})
}
