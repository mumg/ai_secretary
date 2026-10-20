package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func workflowPromptModel(t *testing.T, s *Server, answer func(M) M) {
	t.Helper()
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-workflow-editor"}}})
			return
		}
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": string(workflowJSON(answer(body)))}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(endpoint.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": endpoint.URL, "model": "synthetic-workflow-editor", "context_length": 131072}}}, 200)
}

func TestWorkflowPromptPreviewAndMissingInformation(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	proposed := workflowDecode(workflowMap(g))
	proposed.Nodes[1].Name = "Synthetic changed finish"
	question := false
	workflowPromptModel(t, s, func(body M) M {
		raw := string(workflowJSON(body["messages"]))
		for _, required := range []string{"edit-workflow", "core.trigger", "meeting_result", "component"} {
			// The definition name is intentionally not part of the model input.
			if !strings.Contains(raw, required) {
				t.Errorf("missing skill/catalog input: %s", required)
			}
		}
		if question {
			return M{"summary": "Нужна родительская страница", "questions": []string{"Какой ID скрыт за XXXX?"}, "graph": nil}
		}
		return M{"summary": "Изменено название этапа", "questions": []string{}, "graph": workflowMap(proposed)}
	})
	before := call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200)
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Rename the final step", "revision": 2}, 200).(map[string]any))
	if response["ready"] != true || len(response["changes"].([]any)) == 0 {
		t.Fatal("valid proposal not available", response)
	}
	after := call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200)
	if string(workflowJSON(before)) != string(workflowJSON(after)) {
		t.Fatal("preview modified the definition")
	}
	var runs int
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM wf_runs WHERE definition_id=$1", id).Scan(&runs))
	if runs != 0 {
		t.Fatal("preview executed the workflow")
	}
	question = true
	response = M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Publish synthetic meeting results under XXXX", "revision": 2}, 200).(map[string]any))
	if response["ready"] != false || response["graph"] != nil || len(response["questions"].([]any)) != 1 {
		t.Fatal(response)
	}
}

func TestWorkflowPromptValidationAndStaleDraft(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	mode := "invalid"
	calls := 0
	workflowPromptModel(t, s, func(body M) M {
		calls++
		proposed := workflowDecode(workflowMap(g))
		if mode == "invalid" {
			proposed.Nodes[1].Type = "synthetic.missing"
		}
		if mode == "concurrent" {
			check(s.Pool.QueryRow(context.Background(), "UPDATE wf_definitions SET draft_revision=draft_revision+1 WHERE id=$1 RETURNING draft_revision", id).Scan(new(int)))
		}
		return M{"summary": "Synthetic proposal", "questions": []string{}, "graph": workflowMap(proposed)}
	})
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic edit", "revision": 2}, 200).(map[string]any))
	if response["ready"] != false || len(response["issues"].([]any)) == 0 {
		t.Fatal("unknown component accepted", response)
	}
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic edit", "revision": 1}, 409)
	if calls != 2 {
		t.Fatal("stale request reached model")
	}
	mode = "concurrent"
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic edit", "revision": 2}, 409)
}

func TestWorkflowPromptSecretsAndSnapshots(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Component = M{"credential": "synthetic-secret"}
	cleaned := workflowPromptGraph(g)
	if len(cleaned.Nodes[0].Component) != 0 {
		t.Fatal("snapshot exposed")
	}
	g.Nodes[1].Parameters = M{"password": "synthetic-secret"}
	id := workflowTestDefinition(t, s, g)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic edit", "revision": 2}, 422)
}

func TestWorkflowPromptMeetingPublicationProposal(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	source := trackingSource(t, s, "confluence", "confluence_resources", "pages")
	sourceID := str(source, "id")
	endpoint := "/api/v1/admin/plugins/" + sourceID
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-private-token", "tracking_scopes": "[]"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	original := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, original)
	graph := workflowLinear([]string{"core.trigger", "core.condition", "core.javascript", "core.set", "core.confluence.publish", "core.finish"})
	graph.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	graph.Nodes[1].Parameters = M{"path": "title", "operator": "contains", "value": "Технический совет"}
	graph.Connections["step-1"]["main"] = append(graph.Connections["step-1"]["main"], []workflowConnection{{Node: "step-5", Type: "main", Index: 0}})
	graph.Nodes[2].Parameters = M{"code": `context.page_title=envelope.title+' · '+new Date(envelope.date).toISOString().slice(0,10); context.body=envelope.original.summary; return context;`}
	graph.Nodes[3].Parameters = M{"values": M{"title": "=context.page_title"}}
	graph.Nodes[4].Parameters = M{"plugin_id": sourceID, "parent_page_id": "42", "operation": "create"}
	workflowPromptModel(t, s, func(body M) M {
		text := string(workflowJSON(body["messages"]))
		if strings.Contains(text, "synthetic-private-token") || strings.Contains(text, "https://wiki.example.test") {
			t.Error("source credentials/settings sent to model")
		}
		if !strings.Contains(text, sourceID) {
			t.Error("publication source missing from catalog")
		}
		return M{"summary": "Публикация результатов с датой UTC", "questions": []string{}, "graph": workflowMap(graph)}
	})
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Prepare a synthetic meeting publication under page 42", "revision": 2}, 200).(map[string]any))
	if response["ready"] != true {
		t.Fatal(response)
	}
	env := M{"date": "2026-01-02T01:00:00+03:00", "title": "Технический совет", "original": M{"summary": "Synthetic summary"}, "context": M{"preserved": true}}
	result := workflowJavaScript(context.Background(), graph.Nodes[2], env)
	if str(result, "page_title") != "Технический совет · 2026-01-01" || str(result, "body") != "Synthetic summary" || !boolean(result, "preserved") {
		t.Fatal(result)
	}
	graph.Nodes[4].Parameters["parent_page_id"] = "XXXX"
	response = M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic placeholder", "revision": 2}, 200).(map[string]any))
	if response["ready"] != false || len(response["issues"].([]any)) == 0 {
		t.Fatal("placeholder accepted", response)
	}
}
