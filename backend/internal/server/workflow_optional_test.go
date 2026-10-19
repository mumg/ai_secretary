package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func workflowOptionalFixtureGraph() workflowGraph {
	g := workflowLinear([]string{"core.trigger", "core.optional", "core.finish", "core.set"})
	delete(g.Connections, "step-2")
	g.Nodes[1].Parameters = M{"package_id": "synthetic_transfer_package", "capability_id": "processing", "component_id": "transform", "component_version": 1, "config": M{}}
	g.Nodes[3].Parameters = M{"values": M{"context.fallback": true}}
	g.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-2", Type: "main"}}, {{Node: "step-3", Type: "main"}}}}
	g.Connections["step-3"] = map[string][][]workflowConnection{"main": {{{Node: "step-2", Type: "main"}}}}
	return g
}
func workflowOptionalSimulate(t *testing.T, s *Server, g workflowGraph) string {
	t.Helper()
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic optional input"}, 201).(map[string]any)
	id := workflowTestDefinition(t, s, g)
	run := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	return str(run, "id")
}
func TestWorkflowOptionalAbsentBranchAndPortableImport(t *testing.T) {
	s := testServer(t)
	g := workflowOptionalFixtureGraph()
	runID := workflowOptionalSimulate(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || !boolean(obj(obj(run, "output"), "context"), "fallback") {
		t.Fatal("missing optional provider stopped the graph", run)
	}
	seen := false
	for _, raw := range run["history"].([]any) {
		h := raw.(map[string]any)
		if h["kind"] == "optional_skipped" {
			seen = true
		}
	}
	if !seen {
		t.Fatal("skip lost from history")
	}
	// A reference to an absent package is portable and does not become a required dependency.
	id := workflowTestDefinition(t, s, g)
	pack := call(t, s, "GET", "/api/v1/admin/workflows/"+id+"/export", nil, 200)
	report := call(t, s, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if !boolean(report, "ready") {
		t.Fatal("optional absence blocked import", report)
	}
	call(t, s, "POST", "/api/v1/admin/workflow-imports", M{"package": pack}, 201)
	// With no explicit skip edge, the normal continuation receives the original envelope.
	g.Nodes = g.Nodes[:3]
	delete(g.Connections, "step-3")
	g.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-2", Type: "main"}}}}
	runID = workflowOptionalSimulate(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || obj(obj(run, "output"), "context")["fallback"] != nil {
		t.Fatal("implicit skip continuation failed")
	}
}
func TestWorkflowOptionalDelegatesPinnedComponentAndSurfacesErrors(t *testing.T) {
	s := testServer(t)
	credentials := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "optional_processor", "label": "Synthetic optional processor", "permissions": []string{pluginWorkflowExecute}}, 201).(map[string]any)
	component := M{"id": "transform", "name": "Synthetic transform", "version": 1, "outputs": []string{"Done"}, "simulation_safe": true, "parameters_schema": M{"type": "object"}, "writes": []string{"context.answer"}}
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_id='synthetic_transfer_package',capability_id='processing',package_manifest=$1,package_sha256=$2 WHERE id='optional_processor'`, workflowJSON(M{"workflow_components": []M{component}}), strings.Repeat("c", 64))
	check(err)
	call(t, s, "POST", "/api/v1/admin/plugins/optional_processor/enable", M{}, 200)
	seq := 0
	invoke := func(action string, b M, status int) M {
		seq++
		return signedPluginPathCall(t, s, "optional_processor", str(credentials, "secret"), fmt.Sprintf("optional_component_nonce_%08d", seq), "workflow:component-"+action, b, status)
	}
	runID := workflowOptionalSimulate(t, s, workflowOptionalFixtureGraph())
	s.drainWorkflow(context.Background(), runID)
	step := obj(invoke("claim", M{}, 200), "step")
	if step["component"] != "optional_processor:transform" || step["mode"] != "simulation" {
		t.Fatal("optional target was not delegated", step)
	}
	output := workflowClone(obj(step, "input"))
	output["title"] = "forged"
	invoke("complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}, 422)
	output = workflowClone(obj(step, "input"))
	obj(output, "context")["answer"] = "synthetic result"
	invoke("complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}, 200)
	s.drainWorkflow(context.Background(), runID)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || obj(obj(run, "output"), "context")["answer"] != "synthetic result" {
		t.Fatal("target result lost", run["state"])
	}
	runID = workflowOptionalSimulate(t, s, workflowOptionalFixtureGraph())
	s.drainWorkflow(context.Background(), runID)
	step = obj(invoke("claim", M{}, 200), "step")
	invoke("complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "error": "Synthetic provider failure"}, 200)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "FAILED" {
		t.Fatal("installed provider error was silently skipped", run["state"])
	}
}
func TestWorkflowOptionalMRDispatchAndMissingProvider(t *testing.T) {
	s := testServer(t)
	source := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "optional_source", "label": "Synthetic MR source", "permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	seq := 0
	invoke := func(id string, credentials M, action string, b M, status int) M {
		seq++
		return signedPluginPathCall(t, s, id, str(credentials, "secret"), fmt.Sprintf("optional_mr_nonce_%08d", seq), "workflow:"+action, b, status)
	}
	signedPluginPathCall(t, s, "optional_source", str(source, "secret"), "optional_mr_task_nonce_01", "tasks:batch", M{"tasks": []M{{"external_id": "change-optional", "title": "Synthetic change", "status": "NEW"}}}, 200)
	body := M{"workflow_id": "mr_request_workflow", "optional": true, "external_id": "change-optional", "revision": "sha-a", "input": M{"title": "Synthetic change", "content": "Synthetic diff", "complete": true}}
	run := invoke("optional_source", source, "submit", body, 200)
	if duplicate := invoke("optional_source", source, "submit", body, 200); duplicate["id"] != run["id"] {
		t.Fatal("duplicate optional MR")
	}
	s.drainWorkflow(context.Background(), str(run, "id"))
	if polled := invoke("optional_source", source, "poll", M{"run_id": run["id"]}, 200); polled["state"] != "SKIPPED" {
		t.Fatal("missing MR provider did not skip", polled)
	}
	var count int
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM workflow_runs").Scan(&count))
	if count != 0 {
		t.Fatal("missing provider created a legacy execution")
	}
	provider := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "optional_mr_provider", "label": "Synthetic MR workflow", "permissions": []string{pluginWorkflowExecute}}, 201).(map[string]any)
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_id='mr_review_workflow',package_manifest='{"kind":"workflow"}',package_sha256=$1 WHERE id='optional_mr_provider'`, strings.Repeat("d", 64))
	check(err)
	call(t, s, "POST", "/api/v1/admin/plugins/optional_mr_provider/enable", M{}, 200)
	policyJob(t, s, func(q *request) {
		q.workflowInstallPackageDefinitions("optional_mr_provider", []pluginWorkflowDefinition{{ID: "review_mr", Name: "Synthetic MR process", Graph: workflowMRDefault()}})
	})
	// A newly installed subscriber receives this revision independently of the base process.
	previousID := run["id"]
	run = invoke("optional_source", source, "submit", body, 200)
	if run["id"] == previousID {
		t.Fatal("provider installation did not allow a fresh request")
	}
	if claimed := invoke("optional_mr_provider", provider, "claim", M{}, 200); claimed["run"] != nil {
		t.Fatal("MR started before optional node")
	}
	s.drainWorkflow(context.Background(), str(run, "id"))
	claimed := obj(invoke("optional_mr_provider", provider, "claim", M{}, 200), "run")
	if len(claimed) == 0 {
		t.Fatal("loaded MR provider was not called")
	}
	invoke("optional_mr_provider", provider, "complete", M{"run_id": claimed["id"], "lease_token": claimed["lease_token"], "result": M{"summary": "Synthetic review result"}}, 200)
	_, err = s.Pool.Exec(context.Background(), `UPDATE wf_steps SET next_at=now() WHERE run_id=$1 AND state='WAITING_TIME'`, run["id"])
	check(err)
	s.drainWorkflow(context.Background(), str(run, "id"))
	if polled := invoke("optional_source", source, "poll", M{"run_id": run["id"]}, 200); polled["state"] != "COMPLETED" || obj(polled, "result")["summary"] != "Synthetic review result" {
		t.Fatal("MR result not propagated", polled)
	}
}

func TestWorkflowOptionalAvailabilityIsFrozenAtStart(t *testing.T) {
	s := testServer(t)
	runID := workflowOptionalSimulate(t, s, workflowOptionalFixtureGraph())
	workflowTransferPlugin(t, s, "late_optional_provider", 1)
	s.drainWorkflow(context.Background(), runID)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || !boolean(obj(obj(run, "output"), "context"), "fallback") {
		t.Fatal("mid-run installation changed the frozen decision", run["state"])
	}
	// A provider disabled after the snapshot must also be skipped before dispatch.
	runID = workflowOptionalSimulate(t, s, workflowOptionalFixtureGraph())
	call(t, s, "POST", "/api/v1/admin/plugins/late_optional_provider/disable", M{}, 200)
	s.drainWorkflow(context.Background(), runID)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || !boolean(obj(obj(run, "output"), "context"), "fallback") {
		t.Fatal("disabled provider was dispatched", run["state"])
	}
	call(t, s, "POST", "/api/v1/admin/plugins/late_optional_provider/enable", M{}, 200)
	runID = workflowOptionalSimulate(t, s, workflowOptionalFixtureGraph())
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_sha256=$1 WHERE id='late_optional_provider'`, strings.Repeat("e", 64))
	check(err)
	s.drainWorkflow(context.Background(), runID)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "FAILED" {
		t.Fatal("changed pin was silently skipped", run["state"])
	}
}
