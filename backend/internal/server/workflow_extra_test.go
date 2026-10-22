package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWorkflowJavaScriptTransformsContextWithoutHostAccess(t *testing.T) {
	env := M{"date": nil, "source": M{"id": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Synthetic", "original": M{}, "context": M{"count": 2, "preserved": "yes"}}
	node := workflowNode{Parameters: M{"code": `context.count += 3; context.host = [typeof process,typeof require,typeof fetch]; envelope.title='changed'; return context;`}}
	result := workflowJavaScript(context.Background(), node, env)
	if num(result, "count") != 5 || result["preserved"] != "yes" || env["title"] != "Synthetic" || num(obj(env, "context"), "count") != 2 {
		t.Fatal("context transform leaked or lost input", result, env)
	}
	if string(workflowJSON(result["host"])) != `["undefined","undefined","undefined"]` {
		t.Fatal("host capabilities exposed", result)
	}
}
func TestWorkflowJavaScriptRejectsInvalidAndInterruptsLoops(t *testing.T) {
	for _, code := range []string{`return [];`, `context.self=context;`, `return Promise.resolve({});`, `while(true){}`, `function broken(`} {
		t.Run(code, func(t *testing.T) {
			started := time.Now()
			failed := false
			func() {
				defer func() {
					if p := recover(); p != nil {
						e, ok := p.(apiError)
						if !ok || e.Status != 422 {
							t.Fatalf("unexpected failure %v", p)
						}
						failed = true
					}
				}()
				workflowJavaScript(context.Background(), workflowNode{Parameters: M{"code": code, "timeout_ms": 10}}, M{"context": M{}})
			}()
			if !failed || time.Since(started) > time.Second {
				t.Fatal("script was not rejected promptly", time.Since(started))
			}
		})
	}
}
func workflowTransferPlugin(t *testing.T, s *Server, id string, version int) {
	t.Helper()
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Synthetic transfer component", "permissions": []string{pluginWorkflowExecute}}, 201)
	components := []M{{"id": "transform", "name": "Synthetic transformation", "version": version, "icon": "assets/icon.png", "outputs": []string{"Done"}, "parameters_schema": M{"type": "object"}, "writes": []string{"context"}}}
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_id='synthetic_transfer_package',capability_id='processing',package_version='1.0.0',package_manifest=$2,package_sha256=$3 WHERE id=$1`, id, workflowJSON(M{"workflow_components": components}), strings.Repeat("b", 64))
	check(err)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/enable", M{}, 200)
}
func workflowTransferSource(t *testing.T, s *Server, id string) {
	t.Helper()
	_, err := s.job(context.Background(), func(q *request) bool {
		q.insert("communication_sources", M{"id": id, "label": "Synthetic transfer source", "source_type": "exchange", "enabled": true, "settings": M{"password": "synthetic-private-password", "ews_url": "https://private.example.test/ews"}})
		return true
	})
	check(err)
}
func workflowPortableFixture(t *testing.T) M {
	t.Helper()
	source := testServer(t)
	workflowTransferSource(t, source, "original_exchange")
	workflowTransferPlugin(t, source, "original_processor", 1)
	g := workflowLinear([]string{"core.trigger", "core.loop", "original_processor:transform", "core.finish"})
	g.Nodes[0].Parameters = M{"source_ids": []string{"original_exchange"}, "event_types": []string{"email"}}
	body := workflowLinear([]string{"core.trigger", "core.send_mail", "core.finish"})
	body.Nodes[1].Parameters = M{"source_id": "original_exchange", "to": "synthetic@example.test"}
	g.Nodes[1].Parameters = M{"iterations": 1, "body": body}
	id := workflowTestDefinition(t, source, g)
	pack := call(t, source, "GET", "/api/v1/admin/workflows/"+id+"/export", nil, 200).(map[string]any)
	serialized := string(workflowJSON(pack))
	for _, forbidden := range []string{"original_exchange", "original_processor", "synthetic-private-password", "private.example.test", "component_snapshot", "secret_encrypted"} {
		if strings.Contains(serialized, forbidden) {
			t.Fatal("export leaked local data", forbidden)
		}
	}
	if pack["format"] != "improver.workflow" || num(pack, "format_version") != 1 {
		t.Fatal("unversioned export")
	}
	return pack
}
func TestWorkflowPortableImportRemapsAndCreatesDisabledDraft(t *testing.T) {
	pack := workflowPortableFixture(t)
	target := testServer(t)
	workflowTransferSource(t, target, "target_exchange")
	workflowTransferPlugin(t, target, "target_processor", 1)
	report := call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if !boolean(report, "ready") {
		t.Fatal("valid dependencies rejected", report)
	}
	imported := call(t, target, "POST", "/api/v1/admin/workflow-imports", M{"package": pack, "mapping": report["mapping"]}, 201).(map[string]any)
	if imported["enabled"] != false || num(imported, "published_version") != 0 {
		t.Fatal("import activated a workflow", imported)
	}
	g := workflowDecode(imported["draft"])
	if g.Nodes[2].Type != "target_processor:transform" || stringsArray(g.Nodes[0].Parameters["source_ids"])[0] != "target_exchange" {
		t.Fatal("identities not remapped", g)
	}
	body := workflowDecode(g.Nodes[1].Parameters["body"])
	if body.Nodes[1].Parameters["source_id"] != "target_exchange" {
		t.Fatal("nested binding not remapped", body)
	}
	// A previously successful check does not authorize a now-disabled plugin.
	_, err := target.Pool.Exec(context.Background(), `UPDATE plugin_installations SET enabled=false WHERE id='target_processor'`)
	check(err)
	call(t, target, "POST", "/api/v1/admin/workflow-imports", M{"package": pack, "mapping": report["mapping"]}, 422)
}
func TestWorkflowPortableImportMissingIncompatibleAndAmbiguousPlugins(t *testing.T) {
	pack := workflowPortableFixture(t)
	target := testServer(t)
	workflowTransferSource(t, target, "target_exchange")
	report := call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if boolean(report, "ready") || len(report["issues"].([]any)) == 0 {
		t.Fatal("missing plugin accepted")
	}
	call(t, target, "POST", "/api/v1/admin/workflow-imports", M{"package": pack}, 422)
	workflowTransferPlugin(t, target, "wrong_version", 2)
	report = call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if boolean(report, "ready") {
		t.Fatal("incompatible component accepted")
	}
	workflowTransferPlugin(t, target, "compatible_first", 1)
	workflowTransferPlugin(t, target, "compatible_second", 1)
	report = call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 200).(map[string]any)
	if boolean(report, "ready") {
		t.Fatal("ambiguous installation selected silently")
	}
	mapping := obj(report, "mapping")
	obj(mapping, "plugins")["component-1"] = "compatible_second:transform"
	report = call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack, "mapping": mapping}, 200).(map[string]any)
	if !boolean(report, "ready") {
		t.Fatal("explicit installation rejected", report)
	}
}
func TestWorkflowPortableImportRejectsFutureFormatAndSecretFields(t *testing.T) {
	pack := workflowPortableFixture(t)
	target := testServer(t)
	pack["format_version"] = 2
	call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 422)
	pack["format_version"] = 1
	graph := obj(obj(pack, "workflow"), "graph")
	nodes := graph["nodes"].([]any)
	obj(nodes[0].(map[string]any), "parameters")["password"] = "synthetic-secret"
	call(t, target, "POST", "/api/v1/admin/workflow-imports/check", M{"package": pack}, 422)
}
func TestWorkflowJavaScriptSimulationPersistsChangedContext(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic script input"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.javascript", "core.finish"})
	g.Nodes[1].Parameters = M{"code": `context.body='# '+envelope.title; context.count=3;`}
	id := workflowTestDefinition(t, s, g)
	r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(r, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || obj(obj(run, "output"), "context")["body"] != "# Synthetic script input" {
		t.Fatal("script result not persisted", run["state"])
	}
	data, _ := json.Marshal(run["history"])
	if !strings.Contains(string(data), "/context/body") {
		t.Fatal("missing script context history")
	}
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(r, "id")+"/discard-sandbox", M{"include_children": true}, 200)
}
