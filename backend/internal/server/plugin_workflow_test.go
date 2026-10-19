package server

import (
	"context"
	"fmt"
	"testing"
)

func TestWorkflowToolsRejectInvalidArguments(t *testing.T) {
	for _, tc := range []struct {
		op    string
		args  M
		valid bool
	}{
		{"read_file", M{"path": "src/sample.go"}, true},
		{"list_tree", M{}, true},
		{"search_text", M{"query": "sample", "page": float64(2)}, true},
		{"read_file", M{"path": "../secret"}, false},
		{"read_file", M{"path": "src/a", "revision": "other"}, false},
		{"read_file", M{"path": "src/a", "repository": "other"}, false},
		{"list_tree", M{"page": "2"}, false},
		{"list_tree", M{"path": float64(1)}, false},
		{"list_tree", M{"page": float64(0)}, false},
		{"list_tree", M{"page": float64(1.5)}, false},
		{"shell", M{}, false},
	} {
		if validWorkflowTool(tc.op, tc.args) != tc.valid {
			t.Errorf("%s %v: want %v", tc.op, tc.args, tc.valid)
		}
	}
}

func TestWorkflowLeaseRecoveryIsolationAndRevision(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	w := uploadSourcePluginPackage(t, s, rewritePluginManifest(t, testPluginPackage(t, ""), func(m M) {
		m["kind"] = "workflow"
		m["permissions"] = []string{pluginWorkflowExecute, pluginLLMAnalyze}
	}), 201)
	call(t, s, "POST", "/api/v1/admin/plugins/sample_chat/enable", M{}, 200)
	source := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "sample_source", "label": "Synthetic source",
		"permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "other_source", "label": "Other synthetic source",
		"permissions": []string{pluginWorkflowSubmit}}, 201).(map[string]any)
	seq := 0
	invoke := func(id string, credentials M, action string, body M, status int) M {
		t.Helper()
		seq++
		if action == "claim" {
			rows, err := s.Pool.Query(context.Background(), "SELECT id::text FROM wf_runs WHERE legacy_run_id IS NOT NULL AND state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')")
			check(err)
			ids := []string{}
			for rows.Next() {
				var id string
				check(rows.Scan(&id))
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				s.drainWorkflow(context.Background(), id)
			}
		}
		return signedPluginPathCall(t, s, id, str(credentials, "secret"), fmt.Sprintf("workflow_nonce_%08d", seq), "workflow:"+action, body, status)
	}
	signedPluginPathCall(t, s, "sample_source", str(source, "secret"), "workflow_task_nonce_01", "tasks:batch",
		M{"tasks": []M{{"external_id": "change-1", "title": "Synthetic change", "status": "NEW"}}}, 200)
	submit := M{"workflow_id": "sample_chat", "external_id": "change-1", "revision": "sha-a", "input": M{"content": "synthetic diff", "complete": true}}
	run := invoke("sample_source", source, "submit", submit, 200)
	if duplicate := invoke("sample_source", source, "submit", submit, 200); duplicate["id"] != run["id"] {
		t.Fatal("duplicate event created another run")
	}
	invoke("other_source", other, "poll", M{"run_id": run["id"]}, 404)
	claimed := obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	lease := M{"run_id": run["id"], "lease_token": claimed["lease_token"], "checkpoint": M{}}
	invoke("sample_chat", w, "save", M{"run_id": run["id"], "lease_token": claimed["lease_token"], "checkpoint": M{"chunk": 1}}, 200)
	dataBody := M{"run_id": run["id"], "lease_token": claimed["lease_token"], "step": "read_1", "operation": "read_file", "arguments": M{"path": "sample.go"}}
	data := invoke("sample_chat", w, "data", dataBody, 200)
	if duplicate := invoke("sample_chat", w, "data", dataBody, 200); duplicate["id"] != data["id"] {
		t.Fatal("data request was duplicated")
	}
	invoke("other_source", other, "data-complete", M{"id": data["id"], "result": M{"revision": "sha-a", "status": "available", "complete": true}}, 404)
	invoke("sample_source", source, "data-complete", M{"id": data["id"], "result": M{"revision": "sha-b", "status": "available", "complete": true}}, 409)
	invoke("sample_source", source, "data-complete", M{"id": data["id"], "result": M{"revision": "sha-a", "status": "available", "complete": true, "content": "synthetic code", "source_id": "forged"}}, 200)
	resolved := invoke("sample_chat", w, "data", dataBody, 200)
	if obj(resolved, "result")["source_id"] != source["source_id"] {
		t.Fatal("source provenance is not server-owned", resolved)
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE workflow_runs SET lease_until=now()-interval '1 second' WHERE id=$1", run["id"]); err != nil {
		t.Fatal(err)
	}
	reclaimed := obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	if reclaimed["id"] != run["id"] || reclaimed["lease_token"] == claimed["lease_token"] || num(obj(reclaimed, "checkpoint"), "chunk") != 1 {
		t.Fatal("lease recovery lost state", reclaimed)
	}
	invoke("sample_chat", w, "save", lease, 404)
	lease["lease_token"] = reclaimed["lease_token"]
	call(t, s, "POST", "/api/v1/admin/plugins/sample_source/disable", M{}, 200)
	invoke("sample_chat", w, "save", lease, 404)
	call(t, s, "POST", "/api/v1/admin/plugins/sample_source/enable", M{}, 200)
	submit["revision"] = "sha-b"
	newRun := invoke("sample_source", source, "submit", submit, 200)
	invoke("sample_chat", w, "save", lease, 404)
	if old := invoke("sample_source", source, "poll", M{"run_id": run["id"]}, 200); old["state"] != "STALE" {
		t.Fatal("old revision remained active", old)
	}
	claimed = obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	if claimed["id"] != newRun["id"] {
		t.Fatal("wrong revision claimed", claimed)
	}
	if _, err := s.Pool.Exec(context.Background(), "UPDATE workflow_runs SET lease_until=now()-interval '1 second',attempts=3 WHERE id=$1", newRun["id"]); err != nil {
		t.Fatal(err)
	}
	if next := invoke("sample_chat", w, "claim", M{}, 200); next["run"] != nil {
		t.Fatal("unbounded crash retry", next)
	}
	if exhausted := invoke("sample_source", source, "poll", M{"run_id": newRun["id"]}, 200); exhausted["state"] != "FAILED" {
		t.Fatal(exhausted)
	}
}

func TestWorkflowReviewPausesAndResumes(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	w := uploadSourcePluginPackage(t, s, rewritePluginManifest(t, testPluginPackage(t, ""), func(m M) {
		m["kind"] = "workflow"
		m["permissions"] = []string{pluginWorkflowExecute, pluginLLMAnalyze}
	}), 201)
	call(t, s, "POST", "/api/v1/admin/plugins/sample_chat/enable", M{}, 200)
	source := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "sample_source", "label": "Synthetic source",
		"permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "other_source", "label": "Other synthetic source",
		"permissions": []string{pluginWorkflowSubmit}}, 201).(map[string]any)
	seq := 0
	invoke := func(id string, credentials M, action string, body M, status int) M {
		t.Helper()
		seq++
		if action == "claim" {
			rows, err := s.Pool.Query(context.Background(), "SELECT id::text FROM wf_runs WHERE legacy_run_id IS NOT NULL AND state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')")
			check(err)
			ids := []string{}
			for rows.Next() {
				var id string
				check(rows.Scan(&id))
				ids = append(ids, id)
			}
			rows.Close()
			for _, id := range ids {
				s.drainWorkflow(context.Background(), id)
			}
		}
		return signedPluginPathCall(t, s, id, str(credentials, "secret"), fmt.Sprintf("workflow_nonce_%08d", seq), "workflow:"+action, body, status)
	}
	signedPluginPathCall(t, s, "sample_source", str(source, "secret"), "workflow_task_nonce_01", "tasks:batch",
		M{"tasks": []M{{"external_id": "change-1", "title": "Synthetic change", "status": "NEW"}}}, 200)
	submit := M{"workflow_id": "sample_chat", "external_id": "change-1", "revision": "sha-a", "input": M{"content": "synthetic diff", "complete": true}}
	run := invoke("sample_source", source, "submit", submit, 200)
	if duplicate := invoke("sample_source", source, "submit", submit, 200); duplicate["id"] != run["id"] {
		t.Fatal("duplicate event created another run")
	}
	invoke("other_source", other, "poll", M{"run_id": run["id"]}, 404)
	claimed := obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	lease := M{"run_id": run["id"], "lease_token": claimed["lease_token"], "checkpoint": M{}}

	review := M{"run_id": run["id"], "lease_token": lease["lease_token"], "step": "approve_output", "category": "other", "title": "Synthetic proposal", "payload": M{"text": "Original proposal"}}
	item := invoke("sample_chat", w, "review", review, 200)
	if claim := obj(invoke("sample_chat", w, "claim", M{}, 200), "run"); len(claim) != 0 {
		t.Fatal("review did not pause workflow")
	}
	invoke("sample_chat", w, "complete", M{"run_id": run["id"], "lease_token": lease["lease_token"], "result": M{"done": true}}, 404)
	call(t, s, "POST", "/api/v1/review/"+str(item, "id")+"/decision", M{"status": "APPROVED"}, 200)
	resumed := obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	if len(resumed["reviews"].([]any)) != 1 {
		t.Fatal("decision not returned")
	}
	review["lease_token"] = resumed["lease_token"]
	if decision := invoke("sample_chat", w, "review", review, 200); decision["status"] != "APPROVED" {
		t.Fatal("approval lost")
	}
	review["payload"] = M{"text": "Changed proposal"}
	invoke("sample_chat", w, "review", review, 409)
	invoke("sample_chat", w, "complete", M{"run_id": run["id"], "lease_token": resumed["lease_token"], "result": M{"done": true}}, 200)
	submit["revision"] = "sha-rejected"
	rejectedRun := invoke("sample_source", source, "submit", submit, 200)
	claimed = obj(invoke("sample_chat", w, "claim", M{}, 200), "run")
	review["run_id"], review["lease_token"] = rejectedRun["id"], claimed["lease_token"]
	rejectedItem := invoke("sample_chat", w, "review", review, 200)
	call(t, s, "POST", "/api/v1/review/"+str(rejectedItem, "id")+"/decision", M{"status": "REJECTED"}, 200)
	if polled := invoke("sample_source", source, "poll", M{"run_id": rejectedRun["id"]}, 200); polled["state"] != "FAILED" {
		t.Fatal("rejected workflow resumed", polled)
	}
	if claim := obj(invoke("sample_chat", w, "claim", M{}, 200), "run"); len(claim) != 0 {
		t.Fatal("rejected workflow was claimed")
	}

}
