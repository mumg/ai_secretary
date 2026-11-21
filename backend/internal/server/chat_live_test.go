package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestQueuedChatStreamsProgressAndModelAnswer(t *testing.T) {
	for _, provider := range []string{"openai_compatible", "ollama"} {
		t.Run(provider, func(t *testing.T) { testQueuedChatStreamsProgress(t, provider, false) })
	}
	t.Run("split_thinking_boundary", func(t *testing.T) {
		testQueuedChatStreamsProgress(t, "openai_compatible", true)
	})
}

func testQueuedChatStreamsProgress(t *testing.T, provider string, reasoningBoundary bool) {
	t.Helper()
	s := testServer(t)
	release := make(chan struct{})
	releaseModel := sync.OnceFunc(func() { close(release) })
	defer releaseModel()
	requests := make(chan bool, 1)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		messages := workflowRecords(body["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		if str(input, "user_request") != "Нейтральный вопрос" || !boolean(body, "stream") {
			t.Error("invalid streamed model turn")
			http.Error(w, "invalid streamed model turn", http.StatusBadRequest)
			return
		}
		select {
		case requests <- true:
		default:
			t.Error("unexpected model retry")
		}
		prefix := fixtureChatFramePrefix(messages)
		if provider == "ollama" {
			w.Header().Set("Content-Type", "application/x-ndjson")
			fmt.Fprintln(w, string(workflowJSON(M{"message": M{"content": prefix + "MESSAGE\nПервый "}, "done": false})))
			w.(http.Flusher).Flush()
			<-release
			fmt.Fprintln(w, string(workflowJSON(M{"message": M{"content": "ответ\n" + prefix + "END\n"}, "done": true, "done_reason": "stop"})))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		start, end := prefix+"MESSAGE\nПервый ", "ответ\n"+prefix+"END\n"
		if reasoningBoundary {
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": "да\n</thi"}}}}))
			w.(http.Flusher).Flush()
			start, end = "nk>\n\nПервый ", "ответ"
		}
		fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": start}}}}))
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": end}, "finish_reason": "stop"}}}))
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": model.URL, "model": "sample"}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Нейтральный вопрос"}, 202).(map[string]any))
	finished := make(chan bool, 1)
	if reasoningBoundary {
		admitPersistedNativeChat(t, s, row)
		go func() {
			pumpToolWorkflow(t, s, 10)
			finished <- true
		}()
	} else {
		go func() { finished <- s.processChat(context.Background()) }()
	}
	frontend := httptest.NewServer(s)
	defer frontend.Close()
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Get(frontend.URL + "/api/v1/chat/requests/" + str(row, "id") + "/live")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("live status %d", response.StatusCode)
	}
	scanner := bufio.NewScanner(response.Body)
	var stages []string
	seenPartial := false
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "data: ") {
			continue
		}
		var update M
		if err := json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(str(update, "partial_answer"), "</thi") {
			t.Fatal("a provider thinking marker reached the public draft", update)
		}
		stages = append(stages, str(update, "stage"))
		if str(update, "partial_answer") == "Первый " {
			steps := workflowRecords(update["steps"])
			if !slices.ContainsFunc(steps, func(step M) bool { return step["stage"] == "generating" || step["stage"] == "intent" }) ||
				str(update, "stage") != "answer" {
				t.Fatalf("generation or answer progress missing: %v", steps)
			}
			seenPartial = true
			break
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if !seenPartial {
		t.Fatalf("no partial answer, stages: %v", stages)
	}
	response.Body.Close()
	resumed, err := client.Get(frontend.URL + "/api/v1/chat/requests/" + str(row, "id") + "/live")
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Body.Close()
	scanner = bufio.NewScanner(resumed.Body)
	if !scanner.Scan() {
		t.Fatalf("reconnected stream lost draft: %v", scanner.Err())
	}
	var snapshot M
	if err := json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &snapshot); err != nil {
		t.Fatal(err)
	}
	if str(snapshot, "partial_answer") != "Первый " {
		t.Fatalf("reconnected draft: %v", snapshot)
	}
	select {
	case <-requests:
	default:
		t.Fatal("model did not receive the request")
	}
	releaseModel()
	if !<-finished {
		t.Fatal("chat did not complete")
	}
	seenFinal := false
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "data: ") {
			continue
		}
		var update M
		if err := json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update); err != nil {
			t.Fatal(err)
		}
		if str(update, "status") == "COMPLETED" && update["answer"] == "Первый ответ" {
			seenFinal = true
			break
		}
	}
	if !seenFinal {
		t.Fatalf("stream did not finish after partial answer: %v", scanner.Err())
	}
	final := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(row, "id"), nil, 200).(map[string]any))
	if final["answer"] != "Первый ответ" || final["status"] != "COMPLETED" {
		t.Fatalf("final chat: %v", final)
	}
}
