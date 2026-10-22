package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestWorkflowComponentLeaseAndSimulation(t *testing.T) {
	s := testServer(t)
	plugin := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_component", "label": "Synthetic component", "permissions": []string{pluginWorkflowExecute}}, 201).(map[string]any)
	component := M{"id": "publish", "name": "Synthetic publication", "version": 1, "icon": "assets/icon.png", "outputs": []string{"Done"}, "parameters_schema": M{"type": "object", "additionalProperties": false}, "reads": []string{"context.proposal"}, "writes": []string{"context.receipt"}, "side_effects": true, "idempotent": false}
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_manifest=$2,package_sha256=$3 WHERE id=$1`, "synthetic_component", workflowJSON(M{"workflow_components": []M{component}}), strings.Repeat("a", 64))
	check(err)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_component/enable", M{}, 200)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic component input"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.publish", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.proposal": "Synthetic content"}}
	g.Nodes[2].Parameters = M{"component": "synthetic_component:publish", "config": M{}}
	g.Actions = []M{{"id": "publish", "label": "Synthetic publication", "object_types": []string{"task"}, "node": "step-0"}}
	id := workflowTestDefinition(t, s, g)
	seq := 0
	invoke := func(action string, b M, status int) M {
		seq++
		return signedPluginPathCall(t, s, "synthetic_component", str(plugin, "secret"), fmt.Sprintf("synthetic_component_nonce_%08d", seq), "workflow:component-"+action, b, status)
	}
	simulation := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(simulation, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(simulation, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || obj(obj(run, "output"), "context")["simulated_action"] == nil {
		t.Fatal("external action not simulated", run["state"])
	}
	if invoke("claim", M{}, 200)["step"] != nil {
		t.Fatal("simulation dispatched an external write")
	}
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	actions := call(t, s, "GET", "/api/v1/workflow-actions?object_type=task&object_id="+str(task, "id"), nil, 200).(map[string]any)
	start := func() M {
		return call(t, s, "POST", "/api/v1/workflow-actions/"+id+"/publish", M{"object_type": "task", "object_id": task["id"], "revision": actions["revision"], "request_id": newID()}, 202).(map[string]any)
	}
	live := start()
	s.drainWorkflow(context.Background(), str(live, "id"))
	step := obj(invoke("claim", M{}, 200), "step")
	if step["mode"] != "live" || step["operation_id"] != step["id"] {
		t.Fatal("missing stable operation", step)
	}
	_, err = s.Pool.Exec(context.Background(), `UPDATE wf_steps SET lease_until=now()-interval '1 second' WHERE id=$1`, step["id"])
	check(err)
	if invoke("claim", M{}, 200)["step"] != nil {
		t.Fatal("uncertain non-idempotent effect was dispatched twice")
	}
	output := workflowClone(obj(step, "input"))
	obj(output, "source")["id"] = "forged"
	body := M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}
	invoke("complete", body, 422)
	output = workflowClone(obj(step, "input"))
	obj(output, "context")["receipt"] = M{"id": "synthetic-receipt"}
	body["output"] = output
	invoke("complete", body, 200)
	invoke("complete", body, 200)
	s.drainWorkflow(context.Background(), str(live, "id"))
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(live, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" {
		t.Fatal("late receipt not applied", run["state"])
	}
	cancelled := start()
	s.drainWorkflow(context.Background(), str(cancelled, "id"))
	step = obj(invoke("claim", M{}, 200), "step")
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(cancelled, "id")+"/cancel", M{}, 200)
	output = workflowClone(obj(step, "input"))
	obj(output, "context")["receipt"] = M{"id": "synthetic-late-receipt"}
	invoke("complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}, 200)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(cancelled, "id"), nil, 200).(map[string]any)
	if run["state"] != "CANCELLED" {
		t.Fatal("late receipt resumed cancellation")
	}
	found := false
	for _, raw := range run["history"].([]any) {
		if raw.(map[string]any)["kind"] == "effect_after_cancel" {
			found = true
		}
	}
	if !found {
		t.Fatal("late effect lost from audit")
	}
}
