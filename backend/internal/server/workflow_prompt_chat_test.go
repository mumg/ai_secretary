package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func workflowChatWiki(t *testing.T, s *Server) string {
	t.Helper()
	s.Config.DataDir = t.TempDir()
	source := trackingSource(t, s, "confluence", "confluence_resources", "pages")
	id := str(source, "id")
	workflowChatConfigureWiki(t, s, id)
	return id
}
func workflowChatConfigureWiki(t *testing.T, s *Server, id string) {
	t.Helper()
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"base_url": "https://" + id + ".example.test", "auth_type": "pat", "personal_token": "synthetic-chat-secret", "tracking_scopes": "[]"}}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
}
func workflowChatEvents(t *testing.T, client *http.Client, url string, body M, onEvent func(M)) []M {
	t.Helper()
	req := must(http.NewRequest(http.MethodPost, url, strings.NewReader(string(workflowJSON(body)))))
	req.Header.Set("Content-Type", "application/json")
	resp := must(client.Do(req))
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("expected SSE: %d %s", resp.StatusCode, must(io.ReadAll(resp.Body)))
	}
	var events []M
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "data: ") {
			continue
		}
		var event M
		check(json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &event))
		events = append(events, event)
		onEvent(event)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return events
}
func TestWorkflowPromptChatSourcesAndStreaming(t *testing.T) {
	s := testServer(t)
	sourceID := workflowChatWiki(t, s)
	original := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, original)
	proposed := workflowLinear([]string{"core.trigger", "core.set", "core.confluence.publish", "core.finish"})
	proposed.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	proposed.Nodes[1].Parameters = M{"values": M{"context.body": "Synthetic summary"}}
	proposed.Nodes[2].Parameters = M{"parent_page_id": "42", "operation": "create"} // The sole source must be inferred.
	var calls atomic.Int32
	release := make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		if body["stream"] != true {
			t.Error("model transport must use stream=true")
		}
		messages := workflowRecords(body["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		turn := calls.Add(1)
		if strings.Contains(string(workflowJSON(input)), "synthetic-chat-secret") {
			t.Error("credential exposed to model")
		}
		if turn < 3 && str(obj(input, "source_defaults"), "confluence_publish_plugin_id") != sourceID {
			t.Error("sole source not discovered")
		}
		summary, questions, graph := "На какую родительскую страницу публиковать?", []string{"Укажите ID родительской страницы."}, any(nil)
		if turn == 2 {
			history := workflowRecords(input["history"])
			if len(history) != 2 || !strings.Contains(str(history[0], "content"), "meeting") || !strings.Contains(str(history[1], "content"), "родительск") || str(input, "request") != "42" {
				t.Errorf("follow-up lost original request/questions: history=%s request=%q", workflowJSON(history), str(input, "request"))
			}
			summary, questions, graph = "Подготовка публикации", []string{}, workflowMap(proposed)
		}
		if turn == 3 {
			if len(obj(input, "source_defaults")) != 0 {
				t.Error("multiple sources were collapsed to one")
			}
			summary, questions = "Есть два источника.", []string{"Какой из двух источников использовать?"}
		}
		full := fmt.Sprintf(`{"summary":%s,"questions":%s,"graph":%s}`, workflowJSON(summary), workflowJSON(questions), workflowJSON(graph))
		w.Header().Set("Content-Type", "text/event-stream")
		emit := func(text string) {
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": text}}}}))
			http.NewResponseController(w).Flush()
		}
		if turn == 2 {
			prefix := `{"summary":"Подготовка `
			emit(prefix)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			case <-time.After(8 * time.Second):
				t.Error("progress was buffered until completion")
				return
			}
			emit(strings.TrimPrefix(full, prefix))
		} else {
			emit(full)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-chat", "context_length": 131072}}}, 200)
	host := httptest.NewServer(s)
	defer host.Close()
	client := &http.Client{Timeout: 10 * time.Second}
	endpoint := host.URL + "/api/v1/admin/workflows/" + id + "/prompt/stream"
	first := workflowChatEvents(t, client, endpoint, M{"prompt": "Publish synthetic meeting results", "revision": 2}, func(M) {})
	question := obj(first[len(first)-1], "proposal")
	if question["ready"] != false || len(question["questions"].([]any)) != 1 {
		t.Fatal(first)
	}
	streamed := false
	second := workflowChatEvents(t, client, endpoint, M{"prompt": "42", "revision": 2, "history": []M{{"role": "user", "content": "Publish synthetic meeting results"}, {"role": "assistant", "content": str(question, "summary")}}}, func(event M) {
		if event["type"] == "progress" && str(event, "text") != "" && !streamed {
			streamed = true
			close(release)
		}
	})
	result := obj(second[len(second)-1], "proposal")
	if !streamed || result["ready"] != true {
		t.Fatal("missing live/final response", second)
	}
	graph := workflowDecode(result["graph"])
	if str(graph.Nodes[2].Parameters, "plugin_id") != sourceID {
		t.Fatal("sole source not filled", graph)
	}
	actual := M(call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any))
	if num(actual, "draft_revision") != 2 {
		t.Fatal("chat changed the draft")
	}
	other := M(call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{"label": "Synthetic second wiki", "capability_id": "pages"}, 201).(map[string]any))
	workflowChatConfigureWiki(t, s, str(other, "id"))
	third := workflowChatEvents(t, client, endpoint, M{"prompt": "Prepare publication", "revision": 2}, func(M) {})
	if obj(third[len(third)-1], "proposal")["ready"] != false {
		t.Fatal("ambiguous sources accepted", third)
	}
}

func TestWorkflowPromptChatCancellation(t *testing.T) {
	s := testServer(t)
	id := workflowTestDefinition(t, s, workflowLinear([]string{"core.trigger", "core.finish"}))
	started, cancelled := make(chan struct{}), make(chan struct{})
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(cancelled)
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{\\\"summary\\\":\\\"Начало\"}}]}\n\n")
		http.NewResponseController(w).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-chat", "context_length": 131072}}}, 200)
	host := httptest.NewServer(s)
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := must(http.NewRequestWithContext(ctx, http.MethodPost, host.URL+"/api/v1/admin/workflows/"+id+"/prompt/stream", strings.NewReader(`{"prompt":"Synthetic request","revision":2}`)))
	req.Header.Set("Content-Type", "application/json")
	resp := must(http.DefaultClient.Do(req))
	defer resp.Body.Close()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("upstream not started")
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream cancellation was lost")
	}
}

func TestWorkflowPromptPartialSummary(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"summary":"Текст`, "Текст"},
		{`{"summary":"Текст\\`, "Текст\\"},
		{`{"summary":"Текст\`, "Текст"},
		{`{"summary":"Текст\u04`, "Текст"},
		{`{"summary":"Он сказал: \"да\"","graph":{}}`, `Он сказал: "да"`},
		{`{"graph":{}}`, ""},
	} {
		if got := workflowPromptSummary(tc.input); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.input, got, tc.want)
		}
	}
}
