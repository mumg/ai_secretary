package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowConfluencePermanentPaletteAndConnection(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	catalog := func() []M {
		return workflowRecords(call(t, s, "GET", "/api/v1/admin/workflow-components", nil, 200).(map[string]any)["items"])
	}
	assertPalette := func(wantConnections int) {
		t.Helper()
		nodes, connections := 0, 0
		for _, c := range catalog() {
			if c["id"] == "core.confluence.publish" {
				nodes++
			}
			if c["package_id"] == "confluence_resources" && strings.HasSuffix(str(c, "id"), ":publish_page") {
				connections++
				if str(c, "source_label") != "Synthetic wiki source" || str(c, "source_id") == "" || c["is_adapter"] != nil {
					t.Fatal("catalog must identify the ordinary source", c)
				}
				if !boolean(c, "hidden") {
					t.Fatal("duplicate connection component in palette")
				}
			}
		}
		if nodes != 1 || connections != wantConnections {
			t.Fatalf("palette: nodes=%d connections=%d", nodes, connections)
		}
		policyJob(t, s, func(q *request) {
			input, providers := q.workflowPromptInput(M{"prompt": "Prepare a synthetic workflow"}, workflowLinear([]string{"core.trigger", "core.finish"}))
			visible := chatCatalogTool(workflowRecords(input["components"]), "core.confluence.publish") != nil
			if visible != (wantConnections > 0) || len(providers) != wantConnections {
				t.Fatalf("LLM catalog: publication=%v connections=%d, want %d", visible, len(providers), wantConnections)
			}
		})
	}
	assertPalette(0)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.confluence.publish", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.body": "Synthetic Markdown", "title": "2026-10-20"}}
	id := workflowTestDefinition(t, s, g)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 422)
	archive := filepath.Join(t.TempDir(), "confluence.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/confluence/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, output)
	}
	data, err := os.ReadFile(archive)
	check(err)
	uploadSourcePluginPackage(t, s, data, 201)
	assertPalette(0)
	adapter := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{"capability_id": "pages", "label": "Synthetic wiki source"}, 201).(map[string]any)
	aid := str(adapter, "id")
	assertPalette(0) // Starting the setup wizard is not a connected source.
	endpoint := "/api/v1/admin/plugins/" + aid
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-token"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	assertPalette(1)
	g.Nodes[2].Parameters = M{"plugin_id": aid, "parent_page_id": "42"}
	g.Actions = []M{{"id": "publish", "label": "Synthetic publication", "object_types": []string{"task"}, "node": "step-0"}}
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic publication", "revision": 2, "graph": g}, 200)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 3}, 200)
	pack := call(t, s, "GET", "/api/v1/admin/workflows/"+id+"/export", nil, 200).(map[string]any)
	if strings.Contains(string(workflowJSON(pack)), aid) {
		t.Fatal("export leaked connection identity")
	}
	report := call(t, s, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if report["ready"] != true {
		t.Fatal("connection binding cannot be imported", report)
	}
	imported := call(t, s, "POST", "/api/v1/admin/workflow-imports", M{"package": pack, "mapping": report["mapping"]}, 201).(map[string]any)
	importedGraph := workflowDecode(imported["draft"])
	if importedGraph.Nodes[2].Parameters["plugin_id"] != aid {
		t.Fatal("import lost connection binding")
	}
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic document"}, 201).(map[string]any)
	sim := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(sim, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(sim, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" {
		t.Fatal("simulation failed", run["state"], run["error"])
	}
	actions := call(t, s, "GET", "/api/v1/workflow-actions?object_type=task&object_id="+str(task, "id"), nil, 200).(map[string]any)
	live := call(t, s, "POST", "/api/v1/workflow-actions/"+id+"/publish", M{"object_type": "task", "object_id": task["id"], "revision": actions["revision"], "request_id": newID()}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(live, "id"))
	var encrypted string
	check(s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", aid).Scan(&encrypted))
	secret := must(s.Config.Decrypt(encrypted))
	claim := signedPluginPathCall(t, s, aid, secret, "synthetic_publish_claim_0001", "workflow:component-claim", M{}, 200)
	step := obj(claim, "step")
	if step["run_id"] != live["id"] || obj(step, "parameters")["parent_page_id"] != "42" {
		t.Fatal("connection did not receive publication")
	}
	if str(obj(step, "input"), "title") != "2026-10-20" || str(obj(obj(step, "input"), "context"), "body") != "Synthetic Markdown" {
		t.Fatal("publication did not receive the transformed title and body")
	}
	// Connection credentials still cannot ingest data on behalf of a source.
	signedPluginPathCall(t, s, aid, secret, "synthetic_resource_claim_0001", "resource-jobs:claim", M{}, 200)
	output := workflowClone(obj(step, "input"))
	obj(output, "context")["confluence_publication"] = M{"id": "100", "version": 1}
	signedPluginPathCall(t, s, aid, secret, "synthetic_publish_complete_0001", "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}, 200)
	s.drainWorkflow(context.Background(), str(live, "id"))
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(live, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" {
		t.Fatal("publication did not finish", run["state"], run["error"])
	}
	call(t, s, "POST", endpoint+"/disable", M{}, 200)
	assertPalette(0)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 3}, 422)
}
