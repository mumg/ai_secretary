package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func routingConnection(t *testing.T, s *Server, label, provider, url, model, key string, settings M) M {
	t.Helper()
	return M(call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": label, "provider": provider, "base_url": url, "model": model, "api_key": key, "settings": settings}, 201).(map[string]any))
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
	routingModel(t, s, "plugin:sample_wiki:review", M{}, M{"connection_id": c["id"], "settings": M{}})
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
	routingModel(t, s, "freeform", M{}, M{"connection_id": c["id"], "settings": M{}})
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
	if len(budgets) != 2 || budgets[0] != -1 || budgets[1] != -1 {
		t.Fatalf("probe replaced configured/automatic output budget: %v", budgets)
	}
}

func routingModel(t *testing.T, s *Server, kind string, settings M, selected M) {
	t.Helper()
	merged := copyMap(settings)
	for key, value := range obj(selected, "settings") {
		merged[key] = value
	}
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/"+kind, M{"connection_id": selected["connection_id"], "settings": merged}, 200)
}

func TestAssignedModelsFollowPurposeAndPreserveDefaultInheritance(t *testing.T) {
	s := testServer(t)
	first := routingConnection(t, s, "Initial default", "openai_compatible", "https://first.example.test/v1", "first-model", "first-key", M{})
	explicit := routingConnection(t, s, "Selected model", "openai_compatible", "https://selected.example.test/v1", "selected-model", "selected-key", M{"temperature": .7})
	replacement := routingConnection(t, s, "New default", "openai_compatible", "https://new.example.test/v1", "new-model", "new-key", M{})
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(first, "id")+"/default", M{}, 200)
	routingModel(t, s, "archive_answer", M{"temperature": .2}, M{"connection_id": explicit["id"]})
	for _, want := range []string{"first-model", "new-model"} {
		if want == "new-model" {
			call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(replacement, "id")+"/default", M{}, 200)
		}
		policyJob(t, s, func(q *request) {
			inherited := q.llmRoute("task_formalization")
			selected := q.llmRoute("archive_answer")
			if str(inherited, "model") != want || str(inherited, "connection_id") != "default" {
				t.Fatal("default inheritance lost", inherited)
			}
			if str(selected, "model") != "selected-model" || str(selected, "api_key") != "selected-key" || num(selected, "temperature") != .2 {
				t.Fatal("assignment lost connection settings", selected)
			}
		})
	}
	call(t, s, "DELETE", "/api/v1/admin/llm/connections/"+str(explicit, "id"), nil, 409)
	routingModel(t, s, "archive_answer", M{}, M{"connection_id": "default"})
	call(t, s, "DELETE", "/api/v1/admin/llm/connections/"+str(explicit, "id"), nil, 204)
}

func TestLLMRequestTypesUseOnlyTheirAssignedModels(t *testing.T) {
	s := testServer(t)
	var calls []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		model := str(body, "model")
		calls = append(calls, model)
		if r.Header.Get("Authorization") != "Bearer "+map[string]string{"analysis": "analysis-key", "answer": "answer-key"}[model] {
			t.Error("credentials crossed assignments")
		}
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic answer"}}}})
	}))
	defer upstream.Close()
	for _, item := range []struct{ purpose, model, key string }{{"message_analysis", "analysis", "analysis-key"}, {"archive_answer", "answer", "answer-key"}} {
		connection := routingConnection(t, s, item.model, "openai_compatible", upstream.URL, item.model, item.key, M{})
		routingModel(t, s, item.purpose, M{}, M{"connection_id": connection["id"]})
		if _, err := runRoutedLLM(t, s, item.purpose); err != nil {
			t.Fatal(err)
		}
	}
	if fmt.Sprint(calls) != "[analysis answer]" {
		t.Fatal(calls)
	}
}

func TestAssignedModelErrorsNeverSwitchToAnotherConnection(t *testing.T) {
	for _, status := range []int{200, 400, 401, 403, 404, 408, 413, 422, 429, 500, 502, 503, 504} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			s := testServer(t)
			calls, otherCalls := 0, 0
			recovered := false
			selected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if recovered {
					writeJSON(w, 200, M{"message": M{"content": "Recovered"}})
					return
				}
				if status == 200 {
					writeJSON(w, 200, M{"message": M{"content": ""}})
				} else {
					writeJSON(w, status, M{"error": "Synthetic failure"})
				}
			}))
			defer selected.Close()
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				otherCalls++
				writeJSON(w, 200, M{"message": M{"content": "Wrong model"}})
			}))
			defer other.Close()
			a := routingConnection(t, s, "Selected", "ollama", selected.URL, "selected", "", M{})
			b := routingConnection(t, s, "Other", "ollama", other.URL, "other", "", M{})
			call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(b, "id")+"/default", M{}, 200)
			routingModel(t, s, "archive_answer", M{}, M{"connection_id": a["id"]})
			if _, err := runRoutedLLM(t, s, "archive_answer"); err == nil || calls == 0 || otherCalls != 0 {
				t.Fatal("failed request switched models", err, calls, otherCalls)
			}
			recovered = true
			result, err := runRoutedLLM(t, s, "archive_answer")
			if err != nil || str(result, "answer") != "Recovered" || otherCalls != 0 {
				t.Fatal("retry changed assignment", result, err, otherCalls)
			}
		})
	}
}

func TestLLMRouteRejectsCascadesAndPersonalSettings(t *testing.T) {
	s := testServer(t)
	for _, body := range []M{
		{"steps": []M{{"connection_id": "default"}}},
		{"connection_id": "default", "steps": []M{{"connection_id": "default"}, {"connection_id": "default"}}},
		{"connection_id": "default", "settings": M{"prompt_correction": "obsolete"}},
		{"connection_id": "default", "api_key": "must-not-be-stored"},
		{"connection_id": "default", "settings": M{"temperature": 9}},
	} {
		call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/archive_answer", body, 422)
	}
	for _, settings := range []M{{"llm_prompt_corrections": M{"archive_answer": "obsolete"}}, {"llm": M{"prompt_correction": "obsolete"}}} {
		call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": settings}, 422)
	}
	call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic", "provider": "ollama", "base_url": "http://127.0.0.1:11434", "model": "synthetic", "settings": M{"prompt_correction": "obsolete"}}, 422)
	list := M(call(t, s, "GET", "/api/v1/admin/llm/analysis-types", nil, 200).(map[string]any))
	for _, raw := range list["items"].([]any) {
		row := M(raw.(map[string]any))
		if row["connection_id"] != "default" || row["steps"] != nil {
			t.Fatal("cascade API remains", row)
		}
	}
}
