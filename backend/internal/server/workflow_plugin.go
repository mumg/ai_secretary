package server

import "strings"

func (s *Server) workflowPluginRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/workflow:component-claim", true, func(q *request) any {
		p, _ := q.workflowBody(pluginWorkflowExecute)
		rows := q.wfRows(`SELECT s.id,s.run_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE s.state='WAITING_PLUGIN' AND s.operation->>'plugin_id'=$1 AND s.operation->>'digest'=$2 AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') AND (NOT $3::boolean OR r.object_type NOT IN ('rag_file','rag_source_file')) AND r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') AND (s.lease_until IS NULL OR (s.lease_until<now() AND (s.operation->>'side_effects' IS DISTINCT FROM 'true' OR s.operation->>'idempotent'='true'))) ORDER BY (r.object_type='chat') DESC,s.created_at FOR UPDATE OF r,s SKIP LOCKED LIMIT 1`, p["id"], p["package_sha256"], q.processingPaused())
		if len(rows) == 0 {
			return M{"step": nil}
		}
		step := q.wfOne(`SELECT * FROM wf_steps WHERE id=$1`, rows[0]["id"])
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, step["run_id"])
		if boolean(obj(step, "operation"), "side_effects") && !q.workflowActionFresh(run) {
			q.wfExec(`UPDATE wf_steps SET state='FAILED',error='The action object changed before dispatch',updated_at=now() WHERE id=$1`, step["id"])
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "stale_action", M{})
			q.workflowRunState(run)
			return M{"step": nil}
		}
		var binaryInputs M
		var workspace M
		if boolean(obj(p, "package_manifest"), "workspace_files") {
			var problem string
			workspace, problem = q.preparePluginWorkspace(p, step)
			if problem != "" {
				q.wfExec("UPDATE wf_steps SET state='FAILED',error=$2,lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1", step["id"], bounded(problem, 1000))
				q.wfHistory(run["id"], step["id"], str(step, "node_id"), "file_input_unavailable", M{"message": problem})
				q.workflowRunState(run)
				return M{"step": nil}
			}
		}
		if pluginBinary(p) && !boolean(obj(p, "package_manifest"), "workspace_files") {
			var problem string
			binaryInputs, problem = q.pluginBinaryInputs(p, step)
			if problem != "" {
				q.wfExec("UPDATE wf_steps SET state='FAILED',error=$2,lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1", step["id"], bounded(problem, 1000))
				q.wfHistory(run["id"], step["id"], str(step, "node_id"), "binary_input_unavailable", M{})
				q.workflowRunState(run)
				return M{"step": nil}
			}
		}
		token := newID()
		q.wfExec(`UPDATE wf_steps SET lease_token=$2,lease_until=now()+interval '10 minutes' WHERE id=$1`, step["id"], token)
		watchCancel := q.workflowChatRequestID(run) != ""
		if pluginBinary(p) {
			claimed := M{"id": step["id"], "run_id": run["id"], "lease_token": token, "component": obj(step, "operation")["component"], "parameters": pluginBinaryParameters(obj(obj(step, "operation"), "parameters")), "mode": run["mode"], "watch_cancel": watchCancel, "operation_id": step["id"], "file_transport": "binary"}
			if boolean(obj(p, "package_manifest"), "workspace_files") {
				claimed["workspace"] = workspace
			} else {
				claimed["binary_inputs"] = binaryInputs
			}
			return M{"step": claimed}
		}
		return M{"step": M{"id": step["id"], "run_id": run["id"], "lease_token": token, "component": obj(step, "operation")["component"], "parameters": obj(step, "operation")["parameters"], "input": step["input"], "mode": run["mode"], "watch_cancel": watchCancel, "operation_id": step["id"]}}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:component-status", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		if !validUUID(str(b, "step_id")) || !validUUID(str(b, "lease_token")) {
			fail(422, "Invalid step lease")
		}
		rows := q.wfRows(`SELECT r.mode,r.object_type,r.object_id,r.parent_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
			WHERE s.id=$1 AND s.lease_token=$2 AND s.lease_until>now()
			AND s.operation->>'plugin_id'=$3 AND s.operation->>'digest'=$4
			AND s.state='WAITING_PLUGIN' AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED')`,
			b["step_id"], b["lease_token"], p["id"], p["package_sha256"])
		if len(rows) == 0 {
			return M{"active": false}
		}
		chatID := q.workflowChatRequestID(rows[0])
		active := chatID == "" || len(q.rows(`SELECT id FROM chat_requests WHERE id::text=$1 AND control_state='CANCELLED'`, chatID)) == 0
		return M{"active": active}
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:component-complete", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		if !validUUID(str(b, "step_id")) || !validUUID(str(b, "lease_token")) {
			fail(422, "Invalid step lease")
		}
		initial := q.wfOne(`SELECT run_id FROM wf_steps WHERE id=$1`, b["step_id"])
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, initial["run_id"])
		step := q.wfOne(`SELECT * FROM wf_steps WHERE id=$1 FOR UPDATE`, b["step_id"])
		operation := obj(step, "operation")
		if operation["plugin_id"] != p["id"] || operation["digest"] != p["package_sha256"] || step["lease_token"] != b["lease_token"] {
			fail(409, "Stale or foreign component lease")
		}
		if !pluginBinary(p) && (b["binary_output"] != nil || b["result"] != nil) {
			fail(422, "Binary transport is not declared")
		}
		if step["state"] == "COMPLETED" {
			if pluginBinary(p) {
				b["output"] = q.pluginBinaryOutput(p, step, run, b)
				q.pluginContextNormalization(step, run, obj(b, "output"), false)
			}
			if string(workflowJSON(step["output"])) != string(workflowJSON(b["output"])) {
				fail(409, "Component result already saved")
			}
			return M{"accepted": true}
		}
		cancelled := run["state"] == "CANCELLED" || run["state"] == "REJECTED"
		// Stop commits its marker before acquiring the workflow locks. Fence late
		// completions in this interval too, preserving receipts for remote effects.
		if chatID := q.workflowChatRequestID(run); !cancelled && chatID != "" {
			cancelled = len(q.rows(`SELECT id FROM chat_requests WHERE id::text=$1 AND control_state='CANCELLED'`, chatID)) != 0
		}
		if cancelled && !boolean(operation, "side_effects") {
			fail(409, "Component is no longer awaited")
		}
		lateEffect := boolean(operation, "side_effects") && (step["state"] == "WAITING_EFFECT" || step["state"] == "WAITING_PLUGIN" || cancelled)
		if step["state"] != "WAITING_PLUGIN" && !lateEffect {
			fail(409, "Component is no longer awaited")
		}
		now := q.one("SELECT now() AS time")
		until := timestamp(step["lease_until"])
		if !lateEffect && (until == nil || !until.After(*timestamp(now["time"]))) {
			fail(409, "Component lease expired")
		}
		if pluginBinary(p) && (cancelled || run["mode"] != "live" || step["state"] != "WAITING_PLUGIN" || until == nil || !until.After(*timestamp(now["time"])) || !q.workflowActionFresh(run)) {
			fail(409, "Binary conversion is no longer active")
		}
		if pluginBinary(p) && str(run, "object_type") == "chat" && len(q.rows("SELECT id FROM chat_requests WHERE id::text=$1 AND control_state<>'RUNNING'", run["object_id"])) > 0 {
			fail(409, "Chat execution is paused")
		}
		if message := str(b, "error"); message != "" {
			state := "FAILED"
			if cancelled {
				state = "CANCELLED"
			}
			if !cancelled && boolean(b, "outcome_unknown") && boolean(operation, "side_effects") {
				state = "WAITING_EFFECT"
			}
			if state == "FAILED" && b["error_code"] == toolNotReachable && b["outcome_unknown"] == false {
				operation["error_code"] = toolNotReachable
			}
			q.wfExec(`UPDATE wf_steps SET state=$3,error=$2,operation=$4,lease_until=NULL,updated_at=now() WHERE id=$1`, step["id"], bounded(message, 1000), state, workflowJSON(operation))
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "component_error", M{"message": bounded(message, 1000), "outcome_unknown": b["outcome_unknown"], "after_cancel": cancelled})
			if !cancelled {
				q.workflowRunState(run)
			}
			return M{"accepted": true}
		}
		if pluginBinary(p) {
			b["output"] = q.pluginBinaryOutput(p, step, run, b)
			if problem := q.pluginContextNormalization(step, run, obj(b, "output"), true); problem != "" {
				q.wfExec(`UPDATE wf_steps SET state='FAILED',error=$2,lease_until=NULL,updated_at=now() WHERE id=$1`, step["id"], problem)
				q.wfHistory(run["id"], step["id"], str(step, "node_id"), "context_normalization_conflict", M{"message": problem})
				q.workflowRunState(run)
				return M{"accepted": true}
			}
		}
		output := obj(b, "output")
		node, _ := workflowDecode(run["graph"]).node(str(step, "node_id"))
		ports := intArray(b["outputs"])
		if len(ports) == 0 {
			ports = []int{0}
		}
		component := workflowEffectiveComponent(node)
		if pluginBinary(p) && (boolean(component, "binary_output") || str(component, "preview_format") != "" || len(obj(operation, "context_ref")) > 0) {
			// Raw plugin output was checked before storage. The final envelope
			// includes host-owned file or preview metadata, with its own schema.
			component = workflowClone(component)
			obj(obj(component, "context_schema"), "properties")["tool_result"] = toolCatalogResultSchema(component)
		}
		workflowValidateComponentOutput(component, obj(step, "input"), output, ports)
		if cancelled {
			q.wfExec(`UPDATE wf_steps SET output=$2,updated_at=now() WHERE id=$1`, step["id"], workflowJSON(output))
			if string(workflowJSON(step["output"])) != string(workflowJSON(output)) {
				q.wfHistory(run["id"], step["id"], node.ID, "effect_after_cancel", M{"input": step["input"], "output": output, "changes": workflowDiff(obj(step, "input"), output)})
			}
			return M{"accepted": true, "continued": false}
		}
		q.wfExec(`UPDATE wf_steps SET state='COMPLETED',output=$2,selected_outputs=$3,updated_at=now() WHERE id=$1`, step["id"], workflowJSON(output), workflowJSON(ports))
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "completed", M{"input": step["input"], "output": output, "changes": workflowDiff(obj(step, "input"), output), "outputs": ports})
		q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
		q.workflowAdvance(run)
		return M{"accepted": true}
	})
}

func workflowValidateComponentOutput(component, input, output M, ports []int) {
	validateWorkflowEnvelope(output)
	if schema := obj(component, "context_schema"); len(schema) > 0 && !workflowValidateSchema(schema, obj(output, "context")) {
		fail(422, "Component context does not match its schema")
	}
	for _, change := range workflowDiff(input, output) {
		parts := strings.Split(strings.TrimPrefix(str(change, "path"), "/"), "/")
		for i, p := range parts {
			parts[i] = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		}
		path := strings.Join(parts, ".")
		allowed := false
		for _, field := range stringsArray(component["writes"]) {
			allowed = allowed || path == field || strings.HasPrefix(path, field+".")
		}
		if !allowed {
			fail(422, "Component changed an undeclared field")
		}
	}
	for _, port := range ports {
		if port < 0 || port >= len(stringsArray(component["outputs"])) {
			fail(422, "Invalid component output")
		}
	}
}
