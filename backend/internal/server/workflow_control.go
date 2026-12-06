package server

import (
	"github.com/mumg/ai_secretary/backend/internal/store"
	"strings"
)

func (q *request) workflowCancel(run M, children bool) {
	if str(run, "object_type") == "chat" && run["parent_id"] == nil {
		q.server.revokeSystemDiagnostics("chat:" + str(run, "object_id"))
	} else if run["parent_id"] == nil {
		q.server.revokeSystemDiagnostics("run:" + str(run, "id"))
	}
	for _, table := range []string{"wf_runs", "wf_steps", "wf_reviews"} {
		condition, set := "", ""
		switch table {
		case "wf_runs":
			condition = "id"
			set = "state='CANCELLED',updated_at=now()"
		case "wf_steps":
			condition = "run_id"
			set = "state='CANCELLED',lease_token=CASE WHEN state IN ('WAITING_PLUGIN','WAITING_EFFECT','WAITING_MAIL','WAITING_TOOL') THEN lease_token ELSE NULL END,lease_until=CASE WHEN state IN ('WAITING_PLUGIN','WAITING_EFFECT','WAITING_MAIL','WAITING_TOOL') THEN lease_until ELSE NULL END,updated_at=now()"
		case "wf_reviews":
			condition = "run_id"
			set = "state='CANCELLED',updated_at=now()"
		}
		query := `WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id WHERE $2 OR r.event_key LIKE 'loop:%') UPDATE ` + table + ` SET ` + set + ` WHERE ` + condition + ` IN(SELECT id FROM tree) AND state NOT IN ('COMPLETED','SKIPPED','REJECTED','APPROVED')`
		q.wfExec(query, run["id"], children)
	}
	q.wfHistory(run["id"], nil, "", "cancelled", M{"include_children": children})
}
func (s *Server) workflowControlRoutes() {
	s.route("POST /api/v1/admin/workflow-runs/{id}/discard-sandbox", true, func(q *request) any {
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, q.id("id"))
		if run["mode"] != "simulation" {
			fail(409, "Only a simulation has disposable test data")
		}
		schema := str(run, "sandbox_schema")
		if schema == "" {
			return M{"discarded": true}
		}
		if !strings.HasPrefix(schema, "wf_sim_") {
			fail(409, "Invalid simulation scope")
		}
		if !boolean(q.body(), "include_children") {
			fail(422, "Explicitly include child processes when discarding test data")
		}
		for _, related := range q.wfRows(`SELECT * FROM wf_runs WHERE sandbox_schema=$1 AND parent_id IS NULL ORDER BY created_at`, schema) {
			q.workflowCancel(related, true)
		}
		q.exec("DROP SCHEMA IF EXISTS " + store.Quote(schema) + " CASCADE")
		q.wfExec(`UPDATE wf_runs SET sandbox_schema='' WHERE sandbox_schema=$1`, schema)
		q.wfHistory(run["id"], nil, "", "sandbox_discarded", M{})
		return M{"discarded": true}
	})
	s.route("POST /api/v1/admin/workflow-runs/{id}/restart", true, func(q *request) any {
		b := q.body()
		textField(b, "input", 1, 16, true)
		textField(b, "version", 1, 16, true)
		enum(b, "input", "current", "saved")
		enum(b, "version", "current", "saved")
		previous := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, q.id("id"))
		d := q.workflowDefinition(str(previous, "definition_id"))
		g := workflowDecode(previous["graph"])
		if b["version"] == "saved" {
			d["published_version"] = previous["version"]
		}
		if b["version"] == "current" {
			g = workflowDecode(d["graph"])
		}
		input := obj(previous, "input")
		if b["input"] == "current" {
			kind := str(previous, "object_type")
			if kind == "focused_tasks" {
				kind = "event"
			}
			input = q.workflowInput(kind, str(previous, "object_id"))
		}
		schema := ""
		if previous["mode"] == "simulation" {
			schema = q.workflowSandbox()
		}
		entry := str(previous, "start_node")
		if _, ok := g.node(entry); !ok {
			fail(409, "Choose a start node from the new workflow version")
		}
		run := q.workflowStart(d, g, entry, input, "restart:"+newID(), str(previous, "mode"), str(previous, "object_type"), str(previous, "object_id"), schema, previous["parent_id"])
		if run["mode"] == "live" && run["object_type"] == "event" {
			q.exec(`UPDATE communication_events SET wf_run_id=$2,analysis_state='PROCESSING',analysis_error=NULL,next_analysis_at=NULL WHERE id=$1`, run["object_id"], run["id"])
		}
		q.wfHistory(run["id"], nil, entry, "restarted", M{"previous_run_id": previous["id"], "input": b["input"], "version": b["version"]})
		q.status = 202
		return M{"id": run["id"], "state": run["state"]}
	})
	s.route("POST /api/v1/admin/workflow-steps/{id}/resolve", true, func(q *request) any {
		b := q.body()
		textField(b, "resolution", 1, 32, true)
		enum(b, "resolution", "not_performed", "performed")
		initial := q.wfOne(`SELECT run_id FROM wf_steps WHERE id=$1`, q.id("id"))
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, initial["run_id"])
		step := q.wfOne(`SELECT * FROM wf_steps WHERE id=$1 FOR UPDATE`, q.id("id"))
		if step["state"] != "WAITING_EFFECT" || run["state"] == "CANCELLED" || run["state"] == "REJECTED" {
			fail(409, "Operation is not awaiting reconciliation")
		}
		if obj(step, "operation")["kind"] == "send_mail" {
			if b["resolution"] == "not_performed" {
				q.wfExec(`UPDATE wf_steps SET state='WAITING_MAIL',operation=jsonb_set(operation,'{status}','"PENDING"'),lease_token=NULL,lease_until=NULL,error='',updated_at=now() WHERE id=$1`, step["id"])
				q.workflowRunState(run)
			} else {
				q.workflowFinishMail(run, step, true)
			}
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "effect_reconciled", M{"resolution": b["resolution"]})
			return M{"accepted": true}
		}
		if b["resolution"] == "not_performed" && obj(step, "operation")["kind"] == "calendar_create" {
			q.wfExec(`UPDATE wf_steps SET state='WAITING_TOOL',operation=jsonb_set(operation,'{status}','"PENDING"'),lease_token=NULL,lease_until=NULL,error='',updated_at=now() WHERE id=$1`, step["id"])
		} else if b["resolution"] == "not_performed" && obj(step, "operation")["kind"] == "mcp" {
			q.wfExec(`UPDATE wf_steps SET state='WAITING_PLUGIN',operation=jsonb_set(operation,'{status}','"PENDING"'),lease_token=NULL,lease_until=NULL,error='',updated_at=now() WHERE id=$1`, step["id"])
		} else if b["resolution"] == "not_performed" {
			q.wfExec(`UPDATE wf_steps SET state='WAITING_PLUGIN',lease_token=NULL,lease_until=NULL,error='',updated_at=now() WHERE id=$1`, step["id"])
		} else {
			output := obj(b, "output")
			node, _ := workflowDecode(run["graph"]).node(str(step, "node_id"))
			workflowValidateComponentOutput(workflowEffectiveComponent(node), obj(step, "input"), output, []int{0})
			q.wfExec(`UPDATE wf_steps SET state='COMPLETED',output=$2,selected_outputs='[0]',error='',updated_at=now() WHERE id=$1`, step["id"], workflowJSON(output))
			q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
			q.workflowAdvance(run)
		}
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "effect_reconciled", M{"resolution": b["resolution"], "output": b["output"]})
		return M{"accepted": true}
	})
	s.route("POST /api/v1/admin/workflows/{workflow}/steps/{node}/simulate", true, func(q *request) any {
		b := q.body()
		definition := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, q.r.PathValue("workflow"))
		g := workflowDecode(definition["draft"])
		node, ok := g.node(q.r.PathValue("node"))
		if !ok {
			fail(404, "Workflow node not found")
		}
		input := obj(b, "input")
		validateWorkflowEnvelope(input)
		single := workflowLinear([]string{"core.trigger", node.Type, "core.finish"})
		single.Nodes[1].Name = node.Name
		single.Nodes[1].Parameters = node.Parameters
		single.Nodes[1].Settings = node.Settings
		single.Nodes[1].TypeVersion = node.TypeVersion
		single.Nodes[1].Component = node.Component
		q.validateWorkflow(single)
		schema := q.workflowSandbox()
		run := q.workflowStart(definition, single, single.Nodes[0].ID, input, "node-test:"+newID(), "simulation", "manual_input", "", schema, nil)
		q.status = 202
		return M{"id": run["id"], "state": run["state"]}
	})
}
