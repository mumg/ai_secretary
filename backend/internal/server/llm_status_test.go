package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLLMStatusIncludesEveryConnection(t *testing.T) {
	s := testServer(t)
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"models": []M{{"name": "first"}, {"name": "second"}}})
	}))
	defer local.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-key" {
			t.Error("connection key missing")
		}
		writeJSON(w, 200, M{"data": []M{{"id": "remote"}}})
	}))
	defer remote.Close()
	var disabledCalls atomic.Int32
	disabled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { disabledCalls.Add(1) }))
	defer disabled.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": local.URL, "model": "first"}}}, 200)
	second := routingConnection(t, s, "Second", "ollama", local.URL, "second", "", M{})
	external := routingConnection(t, s, "Remote", "openai_compatible", remote.URL, "remote", "synthetic-key", M{})
	off := routingConnection(t, s, "Disabled", "ollama", disabled.URL, "disabled", "", M{})
	missing := routingConnection(t, s, "Absent", "ollama", local.URL, "missing", "", M{})
	if _, err := s.Pool.Exec(context.Background(), "UPDATE llm_connections SET enabled=false WHERE id=$1", off["id"]); err != nil {
		t.Fatal(err)
	}
	var status M
	for attempt := 0; attempt < 3; attempt++ {
		status = M(call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any))
	}
	found := map[string]M{}
	for _, item := range status["components"].([]any) {
		c := M(item.(map[string]any))
		if c["component_type"] == "llm" {
			found[str(c, "connection_id")] = c
		}
	}
	if len(found) != 5 {
		t.Fatalf("model connections: %v", found)
	}
	for _, id := range []string{"default", str(second, "id"), str(external, "id")} {
		if found[id]["status"] != "OK" {
			t.Fatalf("healthy connection %s = %v", id, found[id])
		}
	}
	if found[str(off, "id")]["status"] != "DISABLED" || disabledCalls.Load() != 0 {
		t.Fatal("disabled model was probed")
	}
	if found[str(missing, "id")]["status"] != "DEGRADED" {
		t.Fatal("absent model was not reported")
	}
	for _, c := range found {
		if !strings.Contains(str(c, "label"), str(c, "model")) {
			t.Fatal("model identity missing")
		}
		if len(c["metric_definitions"].([]any)) != 3 {
			t.Fatal("LLM metrics not declared")
		}
	}
	raw, _ := json.Marshal(status)
	if strings.Contains(string(raw), "synthetic-key") {
		t.Fatal("credentials exposed in status")
	}
	overview := call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if overview["llm_connections"] != float64(5) || overview["llm_connections_enabled"] != float64(4) {
		t.Fatal(overview)
	}
	call(t, s, "DELETE", "/api/v1/admin/llm/connections/"+str(second, "id"), nil, 204)
	overview = call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if overview["llm_connections"] != float64(4) {
		t.Fatal("deleted connection counted")
	}
}
