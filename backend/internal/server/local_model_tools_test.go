package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalModelToolSchemas(t *testing.T) {
	components := localModelToolComponents()
	diagnose, restart := obj(components[0], "parameters_schema"), obj(components[1], "parameters_schema")
	for _, args := range []M{{"action": "snapshot"}, {"action": "poll", "operation_id": newID()}} {
		if !workflowValidateSchema(diagnose, args) {
			t.Fatal("diagnostic arguments rejected", args)
		}
	}
	for _, args := range []M{{"action": "poll"}, {"action": "snapshot", "url": "http://synthetic.invalid"}} {
		if workflowValidateSchema(diagnose, args) {
			t.Fatal("invalid diagnostic arguments accepted", args)
		}
	}
	if !workflowValidateSchema(restart, M{"target": "generation", "require_gpu": true, "model_id": "qwen3-4b-q4-k-m"}) {
		t.Fatal("repair rejected")
	}
	for _, args := range []M{{"target": "all"}, {"target": "embedding", "require_gpu": true, "model_id": "qwen3-4b-q4-k-m"}, {"target": "all", "require_gpu": true, "command": "synthetic-command"}} {
		if workflowValidateSchema(restart, args) {
			t.Fatal("unsafe repair accepted", args)
		}
	}
	if boolean(components[0], "side_effects") || !boolean(components[1], "side_effects") || boolean(components[1], "idempotent") {
		t.Fatal("incorrect effect declaration")
	}
}

func TestLocalModelRepairTransportAndOutcome(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(keyFile, []byte("synthetic-private-key"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RAG_EMBEDDING_KEY_FILE", keyFile)
	id := newID()
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-private-key" {
			t.Error("missing private authentication")
		}
		switch r.URL.Path {
		case "/maintenance/restart/embedding/gpu":
			if r.Method != http.MethodPost || r.Header.Get("Idempotency-Key") != id {
				t.Error("missing idempotency or POST")
			}
			w.WriteHeader(202)
			_ = json.NewEncoder(w).Encode(M{"operation_id": id, "state": "queued"})
		case "/maintenance/" + id:
			if r.Method != http.MethodGet {
				t.Error("poll must not mutate")
			}
			_ = json.NewEncoder(w).Encode(M{"operation_id": id, "state": "failed", "reason_code": "gpu_not_confirmed"})
		default:
			w.WriteHeader(503)
			_ = json.NewEncoder(w).Encode(M{"reason_code": "model_busy", "error": "synthetic confidential input"})
		}
	}))
	defer service.Close()
	t.Setenv("LOCAL_LLM_URL", service.URL)
	q := &request{Context: context.Background()}
	accepted := q.localModelMaintenance("restart", M{"target": "embedding", "require_gpu": true}, id)
	if str(accepted, "state") != "queued" || boolean(accepted, "repair_completed") {
		t.Fatal(accepted)
	}
	polled := q.localModelMaintenance("diagnose", M{"action": "poll", "operation_id": id}, "")
	if str(polled, "state") != "failed" || str(polled, "reason_code") != "gpu_not_confirmed" {
		t.Fatal(polled)
	}
	failed := q.localModelMaintenance("diagnose", M{"action": "snapshot"}, "")
	encoded, _ := json.Marshal(failed)
	if str(failed, "reason_code") != "model_busy" || strings.Contains(string(encoded), "confidential") {
		t.Fatal(failed)
	}
}

func TestLocalModelToolsRequireDiagnosticAuthority(t *testing.T) {
	s := diagnosticTestServer(t)
	s.SystemDiagnosticAccess = func(*http.Request) (string, bool) { return "synthetic-project-reader", false }
	s.SystemDiagnosticAllowed = func(string) bool { return false }
	for _, action := range []string{"diagnose", "restart"} {
		call(t, s, "POST", "/api/v1/admin/llm/local-models/"+action, M{}, 403)
	}
	policyJob(t, s, func(q *request) {
		for _, mode := range []string{"live", "simulation"} {
			result := q.workflowLocalModels(workflowNode{Type: "core.local_models.restart"}, M{}, M{"id": newID()}, M{"id": newID(), "mode": mode}).(M)
			if str(result, "status") != "denied" {
				t.Fatal(result)
			}
		}
	})
}

func TestWorkflowReferencesInToolVariants(t *testing.T) {
	schema := memorySaveSchema()
	for _, tc := range []struct {
		args M
		want bool
	}{
		{M{"title": "Synthetic", "source_run_id": "=context.run_id", "records": "table_rows"}, true},
		{M{"title": "Synthetic", "content": "=original.note"}, true},
		{M{"title": "Synthetic", "content": "=original.note", "records": "table_rows"}, false},
		{M{"title": "Synthetic", "content": "=original.note", "source_run_id": "=context.run_id"}, false},
		{M{"title": "Synthetic", "unknown": "=original.note"}, false},
	} {
		if got := workflowValidateToolParameters(schema, tc.args); got != tc.want {
			t.Errorf("workflow arguments %v: got %t, want %t", tc.args, got, tc.want)
		}
	}
}
