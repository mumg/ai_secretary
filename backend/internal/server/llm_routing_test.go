package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func routingConnection(t *testing.T, s *Server, label, provider, url, model, key string, settings M) M {
	t.Helper()
	return M(call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": label, "provider": provider, "base_url": url, "model": model, "api_key": key, "settings": settings}, 201).(map[string]any))
}
func routingSteps(t *testing.T, s *Server, kind string, settings M, steps ...M) {
	t.Helper()
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/"+kind, M{"settings": settings, "steps": steps}, 200)
}
func runRoutedLLM(t *testing.T, s *Server, purpose string) (M, error) {
	t.Helper()
	var result M
	var failure error
	_, err := s.job(context.Background(), func(q *request) bool {
		result, failure = q.llm("Synthetic system", M{"subject": "Synthetic routing fixture", "text": "Synthetic input"}, "", nil, purpose)
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	return result, failure
}

func TestConnectedModelCanBecomeDefaultWithoutCopyingCredentials(t *testing.T) {
	s := testServer(t)
	empty := M(call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any))
	if len(empty["items"].([]any)) != 0 {
		t.Fatal("unselected local model appeared as a connection")
	}
	if num(M(call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)), "llm_connections") != 0 {
		t.Fatal("unselected local model was counted as a connection")
	}
	_, err := s.job(context.Background(), func(q *request) bool {
		if _, failure := q.llmConnection("default"); failure == nil {
			t.Error("unselected application default was usable")
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-connection-key" {
			t.Error("default route did not reuse connection credentials")
		}
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic answer"}}}})
	}))
	defer endpoint.Close()
	connection := routingConnection(t, s, "Synthetic model", "openai_compatible", endpoint.URL, "synthetic-v1", "synthetic-connection-key", M{"temperature": 0.3})
	id := str(connection, "id")
	unselected := M(call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any))
	if len(unselected["items"].([]any)) != 1 || boolean(M(unselected["items"].([]any)[0].(map[string]any)), "is_selected_default") {
		t.Fatal("saving a connection selected it automatically")
	}
	selected := M(call(t, s, "POST", "/api/v1/admin/llm/connections/"+id+"/default", M{}, 200).(map[string]any))
	if str(obj(obj(selected, "settings"), "llm"), "model") != "synthetic-v1" || !boolean(selected, "llm_api_key_configured") {
		t.Fatal("selected connection was not reflected in default settings")
	}
	read := M(call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any))
	items := read["items"].([]any)
	if len(items) != 1 || !boolean(M(items[0].(map[string]any)), "is_selected_default") || str(M(items[0].(map[string]any)), "model") != "synthetic-v1" {
		t.Fatal("default connection was not identified in the list")
	}
	if num(M(call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)), "llm_connections") != 1 {
		t.Fatal("selected model was counted twice")
	}
	components := M(call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any))["components"].([]any)
	llmCount := 0
	for _, raw := range components {
		if str(M(raw.(map[string]any)), "component_type") == "llm" {
			llmCount++
		}
	}
	if llmCount != 1 {
		t.Fatalf("selected model has %d status components", llmCount)
	}
	if strings.Contains(string(must(json.Marshal(read))), "synthetic-connection-key") {
		t.Fatal("default connection exposed its credential")
	}
	result, err := runRoutedLLM(t, s, "archive_answer")
	if err != nil || str(result, "answer") != "Synthetic answer" {
		t.Fatalf("default route did not use selected connection: %v %v", result, err)
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{}}, 200)
	updated := M(call(t, s, "PUT", "/api/v1/admin/llm/connections/"+id, M{"label": "Synthetic model", "provider": "openai_compatible", "base_url": endpoint.URL, "model": "synthetic-v2", "settings": M{"temperature": 0.4}, "enabled": true}, 200).(map[string]any))
	if str(updated, "model") != "synthetic-v2" {
		t.Fatal("connection edit failed")
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		cfg, cfgErr := q.llmConnection("default")
		if cfgErr != nil || str(cfg, "model") != "synthetic-v2" || str(cfg, "api_key") != "synthetic-connection-key" || num(cfg, "temperature") != 0.4 {
			t.Fatalf("default stopped following selected connection: %v %v", cfg, cfgErr)
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PUT", "/api/v1/admin/llm/connections/"+id, M{"label": "Synthetic model", "provider": "openai_compatible", "base_url": endpoint.URL, "model": "synthetic-v2", "settings": M{}, "enabled": false}, 409)
	call(t, s, "DELETE", "/api/v1/admin/llm/connections/"+id, nil, 409)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": endpoint.URL, "model": "manual-model"}}, "llm_api_key": "manual-key"}, 200)
	read = M(call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any))
	if boolean(M(read["items"].([]any)[0].(map[string]any)), "is_selected_default") {
		t.Fatal("manual default settings did not clear the selected connection")
	}
}

func TestCascadeReusesConnectionsAndOnlyOverridesModelSettings(t *testing.T) {
	s := testServer(t)
	first := routingConnection(t, s, "Initial default", "openai_compatible", "https://first.example.test/v1", "first-model", "first-key", M{"context_length": 8192})
	explicit := routingConnection(t, s, "Explicit model", "openai_compatible", "https://explicit.example.test/v1", "explicit-model", "explicit-key", M{"context_length": 16384, "temperature": 0.7})
	replacement := routingConnection(t, s, "New default", "openai_compatible", "https://new.example.test/v1", "new-model", "new-key", M{"context_length": 32768})
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(first, "id")+"/default", M{}, 200)
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": explicit["id"], "settings": M{"context_length": 4096, "temperature": 0.2}})
	check := func(defaultModel, defaultKey string) {
		t.Helper()
		_, err := s.job(context.Background(), func(q *request) bool {
			inherited, isExplicit := q.llmCascade("task_formalization")
			if isExplicit || len(inherited) != 1 || str(inherited[0], "model") != defaultModel || str(inherited[0], "api_key") != defaultKey {
				t.Errorf("inherited cascade did not follow default connection: %v", inherited)
			}
			selected, isExplicit := q.llmCascade("archive_answer")
			if !isExplicit || len(selected) != 1 || str(selected[0], "model") != "explicit-model" || str(selected[0], "base_url") != "https://explicit.example.test/v1" || str(selected[0], "api_key") != "explicit-key" || num(selected[0], "context_length") != 4096 || num(selected[0], "temperature") != 0.2 {
				t.Errorf("cascade changed connection or ignored model overrides: %v", selected)
			}
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check("first-model", "first-key")
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(replacement, "id")+"/default", M{}, 200)
	check("new-model", "new-key")
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/archive_answer", M{"steps": []M{{"connection_id": explicit["id"], "settings": M{"base_url": "https://wrong.example.test/v1"}}}, "settings": M{}}, 422)
}

func TestLLMRoutingCascadeUsesIndependentCredentialsAndStopsOnSuccess(t *testing.T) {
	s := testServer(t)
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		model := str(body, "model")
		calls = append(calls, model)
		expected := map[string]string{"primary": "first-key", "fallback": "second-key", "unused": "third-key"}[model]
		if r.Header.Get("Authorization") != "Bearer "+expected {
			t.Errorf("credential crossed connections for %s", model)
		}
		if model == "primary" {
			writeJSON(w, 400, M{"error": "context limit"})
			return
		}
		if num(body, "temperature") != 0 || num(body, "max_tokens") != 128 {
			t.Errorf("step overrides not applied: %v", body)
		}
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic successful answer"}}}})
	}))
	defer server.Close()
	first := routingConnection(t, s, "Primary", "openai_compatible", server.URL, "primary", "first-key", M{"temperature": .8})
	second := routingConnection(t, s, "Fallback", "openai_compatible", server.URL, "fallback", "second-key", M{"temperature": .2})
	third := routingConnection(t, s, "Unused", "openai_compatible", server.URL, "unused", "third-key", M{})
	routingSteps(t, s, "archive_answer", M{"max_output_tokens": 128}, M{"connection_id": first["id"], "settings": M{}}, M{"connection_id": second["id"], "settings": M{"temperature": 0}}, M{"connection_id": third["id"], "settings": M{}})
	result, err := runRoutedLLM(t, s, "archive_answer")
	if err != nil || str(result, "answer") != "Synthetic successful answer" {
		t.Fatalf("cascade failed: %v %v", result, err)
	}
	if fmt.Sprint(calls) != "[primary fallback]" {
		t.Fatalf("unexpected calls: %v", calls)
	}
	var model string
	var step int
	if err := s.Pool.QueryRow(context.Background(), "SELECT model,cascade_step FROM llm_recent_requests WHERE outcome='success' ORDER BY id DESC LIMIT 1").Scan(&model, &step); err != nil || model != "fallback" || step != 2 {
		t.Fatalf("missing successful attempt metadata: %s %d %v", model, step, err)
	}
	read := call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200)
	raw := string(must(json.Marshal(read)))
	if strings.Contains(raw, "first-key") || strings.Contains(raw, "api_key_encrypted") {
		t.Fatal("connection read exposed credentials")
	}
	call(t, s, "DELETE", "/api/v1/admin/llm/connections/"+str(first, "id"), nil, 409)
}

func TestLLMRoutingSameModelCanRetryWithDifferentSettings(t *testing.T) {
	s := testServer(t)
	var budgets []float64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		budget := num(obj(body, "options"), "num_predict")
		budgets = append(budgets, budget)
		if budget == 512 {
			writeJSON(w, 200, M{"done_reason": "length", "message": M{"content": "unfinished"}})
			return
		}
		writeJSON(w, 200, M{"message": M{"content": "Complete synthetic answer"}})
	}))
	defer server.Close()
	c := routingConnection(t, s, "Local model", "ollama", server.URL, "synthetic", "", M{})
	routingSteps(t, s, "task_formalization", M{}, M{"connection_id": c["id"], "settings": M{"max_output_tokens": 512}}, M{"connection_id": c["id"], "settings": M{"max_output_tokens": 128, "context_length": 4096}})
	result, err := runRoutedLLM(t, s, "task_formalization")
	if err != nil || str(result, "answer") != "Complete synthetic answer" {
		t.Fatalf("retry failed: %v %v", result, err)
	}
	if fmt.Sprint(budgets) != "[512 128]" {
		t.Fatalf("hidden retries or ignored overrides: %v", budgets)
	}
}

func TestLLMRoutingEmptyAnswerFallsThroughAndSettingsAreTypeScoped(t *testing.T) {
	s := testServer(t)
	calls := 0
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		writeJSON(w, 200, M{"message": M{"content": ""}})
	}))
	defer up.Close()
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"message": M{"content": "Fallback"}})
	}))
	defer fallback.Close()
	a := routingConnection(t, s, "Empty", "ollama", up.URL, "empty", "", M{})
	b := routingConnection(t, s, "Fallback", "ollama", fallback.URL, "fallback", "", M{})
	routingSteps(t, s, "message_analysis", M{"temperature": .6}, M{"connection_id": a["id"], "settings": M{}}, M{"connection_id": b["id"], "settings": M{}})
	result, err := runRoutedLLM(t, s, "message_analysis")
	if err != nil || str(result, "answer") != "Fallback" || calls != 1 {
		t.Fatalf("empty result did not fall through: %v %v", result, err)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		chain, _ := q.llmCascade("task_extraction")
		if len(chain) != 1 || str(chain[0], "connection_id") != "default" || num(chain[0], "temperature") == .6 {
			t.Fatal("type overrides leaked")
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLLMRoutingKeyClearedOnEndpointChangeAndDiscoveryDoesNotLeak(t *testing.T) {
	s := testServer(t)
	original := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, M{"data": []M{{"id": "example"}}}) }))
	defer original.Close()
	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("saved key forwarded to edited endpoint")
		}
		writeJSON(w, 200, M{"data": []M{{"id": "other"}}})
	}))
	defer foreign.Close()
	c := routingConnection(t, s, "External", "openai_compatible", original.URL, "example", "private-test-key", M{})
	call(t, s, "POST", "/api/v1/admin/llm/models", M{"connection_id": c["id"], "provider": "openai_compatible", "base_url": foreign.URL}, 200)
	updated := call(t, s, "PUT", "/api/v1/admin/llm/connections/"+str(c, "id"), M{"label": "Edited", "provider": "openai_compatible", "base_url": foreign.URL, "model": "other", "settings": M{}}, 200).(map[string]any)
	if updated["api_key_configured"] != false {
		t.Fatal("endpoint change retained old credential")
	}
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/archive_answer", M{"steps": []M{{"connection_id": c["id"], "api_key": "must-not-be-stored"}}, "settings": M{}}, 422)
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/archive_answer", M{"steps": []M{{"connection_id": c["id"], "settings": M{"temperature": 9}}}, "settings": M{}}, 422)
}

func TestLLMRoutingCancelledContextNeverStartsFallback(t *testing.T) {
	s := testServer(t)
	calls := 0
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		writeJSON(w, 200, M{"message": M{"content": "answer"}})
	}))
	defer up.Close()
	c := routingConnection(t, s, "Synthetic", "ollama", up.URL, "synthetic", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": c["id"], "settings": M{}}, M{"connection_id": c["id"], "settings": M{}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q := &request{Context: ctx, server: s, db: s.Pool}
	_, err := q.llmProgress("Synthetic", M{"text": "fixture"}, "", nil, nil, "archive_answer")
	if err != context.Canceled || calls != 0 {
		t.Fatalf("cancelled analysis started a model: %v, calls=%d", err, calls)
	}
}

func TestLLMRoutingUnavailableModelWaitsAtSameStep(t *testing.T) {
	for _, status := range []int{401, 403, 404, 408, 429, 500, 502, 503, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := testServer(t)
			var calls []string
			available := false
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body M
				json.NewDecoder(r.Body).Decode(&body)
				model := str(body, "model")
				calls = append(calls, model)
				if model == "first" {
					writeJSON(w, 200, M{"message": M{"content": ""}})
					return
				}
				if model == "waiting" && !available {
					writeJSON(w, status, M{"error": "synthetic unavailable"})
					return
				}
				writeJSON(w, 200, M{"message": M{"content": "Synthetic complete answer"}})
			}))
			defer up.Close()
			a := routingConnection(t, s, "First", "ollama", up.URL, "first", "", M{})
			b := routingConnection(t, s, "Waiting", "ollama", up.URL, "waiting", "", M{})
			c := routingConnection(t, s, "Unused", "ollama", up.URL, "unused", "", M{})
			routingSteps(t, s, "archive_answer", M{}, M{"connection_id": a["id"], "settings": M{}}, M{"connection_id": b["id"], "settings": M{}}, M{"connection_id": c["id"], "settings": M{}})
			_, err := runRoutedLLM(t, s, "archive_answer")
			if err == nil || fmt.Sprint(calls) != "[first waiting]" {
				t.Fatalf("unavailability advanced cascade: %v %v", calls, err)
			}
			_, err = runRoutedLLM(t, s, "archive_answer")
			if err == nil || fmt.Sprint(calls) != "[first waiting waiting]" {
				t.Fatalf("retry did not resume waiting model: %v %v", calls, err)
			}
			available = true
			answer, err := runRoutedLLM(t, s, "archive_answer")
			if err != nil || str(answer, "answer") == "" || fmt.Sprint(calls) != "[first waiting waiting waiting]" {
				t.Fatalf("recovery failed: %v %v", calls, err)
			}
			var count int
			if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM llm_cascade_waits").Scan(&count); err != nil || count != 0 {
				t.Fatalf("waiting cursor not cleared: %d %v", count, err)
			}
		})
	}
}

func TestLLMRoutingConnectionFailureDoesNotAdvance(t *testing.T) {
	s := testServer(t)
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	calls := 0
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		writeJSON(w, 200, M{"message": M{"content": "Unexpected fallback"}})
	}))
	defer up.Close()
	a := routingConnection(t, s, "Offline", "ollama", url, "offline", "", M{})
	b := routingConnection(t, s, "Fallback", "ollama", up.URL, "fallback", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": a["id"], "settings": M{}}, M{"connection_id": b["id"], "settings": M{}})
	if _, err := runRoutedLLM(t, s, "archive_answer"); err == nil || calls != 0 {
		t.Fatalf("network failure advanced cascade: %d %v", calls, err)
	}
	_, err := s.Pool.Exec(context.Background(), "UPDATE llm_connections SET enabled=false WHERE id=$1", a["id"])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runRoutedLLM(t, s, "archive_answer"); err == nil || calls != 0 {
		t.Fatalf("disabled connection advanced cascade: %d %v", calls, err)
	}
}

func TestLLMRoutingPluginDeclarationsAreScopedAndValidated(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		if str(body, "model") != "plugin-review" || num(obj(body, "options"), "temperature") != 0 {
			t.Errorf("plugin declaration settings ignored: %v", body)
		}
		writeJSON(w, 200, M{"message": M{"content": "Synthetic plugin review"}})
	}))
	defer up.Close()
	c := routingConnection(t, s, "Review model", "ollama", up.URL, "plugin-review", "", M{"temperature": .7})
	declaration := []M{{"id": "review", "label": "Synthetic review", "default_settings": M{"temperature": 0}}}
	packageBytes := testSourcePluginPackage(t, "1.0.0", func(m M) {
		m["permissions"] = []string{pluginResourceRead, pluginLLMAnalyze}
		m["analysis_types"] = declaration
		m["source_capabilities"].([]M)[0]["permissions"] = []string{pluginResourceRead, pluginLLMAnalyze}
	})
	uploadSourcePluginPackage(t, s, packageBytes, 201)
	created := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{"capability_id": "pages", "label": "Synthetic review source"}, 201).(map[string]any)
	id := str(created, "id")
	var encrypted string
	if err := s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", id).Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	secret := must(s.Config.Decrypt(encrypted))
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"url": "https://wiki.example.test"}}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
	routingSteps(t, s, "plugin:sample_wiki:review", M{}, M{"connection_id": c["id"], "settings": M{}})
	result := signedPluginPathCall(t, s, id, secret, "routing_plugin_nonce_001", "llm:analyze", M{"input": "Synthetic diff", "request_type": "review"}, 200)
	if str(M(result), "answer") != "Synthetic plugin review" {
		t.Fatal(result)
	}
	signedPluginPathCall(t, s, id, secret, "routing_plugin_nonce_002", "llm:analyze", M{"input": "Synthetic diff", "request_type": "undeclared"}, 422)
	for _, invalid := range []struct {
		name string
		edit func(M)
	}{
		{"missing permission", func(m M) { m["analysis_types"] = declaration }},
		{"duplicate type", func(m M) {
			m["permissions"] = []string{pluginResourceRead, pluginLLMAnalyze}
			m["analysis_types"] = append(declaration, declaration[0])
		}},
		{"secret override", func(m M) {
			m["permissions"] = []string{pluginResourceRead, pluginLLMAnalyze}
			m["analysis_types"] = []M{{"id": "review", "label": "Synthetic", "default_settings": M{"api_key": "forbidden"}}}
		}},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			if _, _, err := inspectPluginPackage(testSourcePluginPackage(t, "1.1.0", invalid.edit)); err == nil {
				t.Fatal("invalid analysis declaration accepted")
			}
		})
	}
}

func TestLLMRoutingFailedStreamsNeverReachSuccessfulOutput(t *testing.T) {
	s := testServer(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/x-ndjson")
		if str(body, "model") == "first" {
			fmt.Fprintln(w, `{"message":{"content":"INVALID PREFIX"},"done":true,"done_reason":"length"}`)
			return
		}
		fmt.Fprintln(w, `{"message":{"content":"Synthetic complete answer"},"done":true}`)
	}))
	defer up.Close()
	a := routingConnection(t, s, "First", "ollama", up.URL, "first", "", M{})
	b := routingConnection(t, s, "Second", "ollama", up.URL, "second", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": a["id"], "settings": M{}}, M{"connection_id": b["id"], "settings": M{}})
	var emitted, partial string
	_, err := s.job(context.Background(), func(q *request) bool {
		result, err := q.llmProgress("Synthetic", M{"text": "Synthetic input"}, "", func(v string) { emitted += v }, func(v string) {
			if strings.Contains(v, "INVALID PREFIX") {
				t.Error("failed model draft escaped")
			}
			partial = v
		}, "archive_answer")
		if err != nil || str(result, "answer") != "Synthetic complete answer" {
			t.Fatalf("stream cascade failed: %v %v", result, err)
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	if emitted != "Synthetic complete answer" || partial != emitted {
		t.Fatalf("wrong stream output: %q %q", emitted, partial)
	}
}

func TestLLMRoutingDeadlinePersistsWaitingStep(t *testing.T) {
	s := testServer(t)
	var calls []string
	recovered := false
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		model := str(body, "model")
		calls = append(calls, model)
		if model == "first" {
			writeJSON(w, 200, M{"message": M{"content": ""}})
			return
		}
		if !recovered {
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		writeJSON(w, 200, M{"message": M{"content": "Synthetic recovered answer"}})
	}))
	defer up.Close()
	defer close(release)
	a := routingConnection(t, s, "First", "ollama", up.URL, "first", "", M{})
	b := routingConnection(t, s, "Waiting", "ollama", up.URL, "waiting", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": a["id"], "settings": M{}}, M{"connection_id": b["id"], "settings": M{}})
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	q := &request{Context: ctx, server: s, db: s.Pool}
	_, err := q.llm("Synthetic system", M{"subject": "Synthetic routing fixture", "text": "Synthetic input"}, "", nil, "archive_answer")
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.unavailable || fmt.Sprint(calls) != "[first waiting]" {
		t.Fatalf("deadline lost safe diagnostic or advanced cascade: %v %v", calls, err)
	}
	recovered = true
	result, err := runRoutedLLM(t, s, "archive_answer")
	if err != nil || str(result, "answer") != "Synthetic recovered answer" || fmt.Sprint(calls) != "[first waiting waiting]" {
		t.Fatalf("deadline retry lost waiting step: %v %v", calls, err)
	}
}

func TestLLMRoutingSetupProbeVerifiesDefaultConnection(t *testing.T) {
	s := testServer(t)
	defaultCalls, alternateCalls := 0, 0
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defaultCalls++
		writeJSON(w, 200, M{"message": M{"content": "Ready"}})
	}))
	defer primary.Close()
	alternate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		alternateCalls++
		writeJSON(w, 200, M{"message": M{"content": "Wrong probe target"}})
	}))
	defer alternate.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": primary.URL}}}, 200)
	c := routingConnection(t, s, "Other", "ollama", alternate.URL, "other", "", M{})
	routingSteps(t, s, "freeform", M{}, M{"connection_id": c["id"], "settings": M{}})
	call(t, s, "POST", "/api/v1/admin/setup-wizard/llm/test", M{}, 200)
	if defaultCalls != 1 || alternateCalls != 0 {
		t.Fatalf("setup verified another model: default=%d alternate=%d", defaultCalls, alternateCalls)
	}
}

func TestLLMRoutingConnectionProbeUsesConfiguredBudget(t *testing.T) {
	s := testServer(t)
	var budgets []float64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		budgets = append(budgets, num(obj(body, "options"), "num_predict"))
		writeJSON(w, 200, M{"message": M{"content": "Ready"}})
	}))
	defer up.Close()
	c := routingConnection(t, s, "Synthetic reasoning model", "ollama", up.URL, "synthetic", "", M{"max_output_tokens": 2048})
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(c, "id")+"/test", M{}, 200)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "context_length": 16384}}}, 200)
	call(t, s, "POST", "/api/v1/admin/llm/connections/default/test", M{}, 200)
	if len(budgets) != 2 || budgets[0] != 2048 || budgets[1] <= 8192 || budgets[1] >= 16384 {
		t.Fatalf("probe replaced configured/automatic output budget: %v", budgets)
	}
}
