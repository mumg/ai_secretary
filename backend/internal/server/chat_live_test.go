package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQueuedChatStreamsProgressAndModelAnswer(t *testing.T) {
	s := testServer(t)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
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
		if boolean(input, "classification_only") {
			writeJSON(w, 200, M{"choices": []M{{"message": M{"content": `{"category":"search"}`}, "finish_reason": "stop"}}})
			return
		}
		if obj(obj(obj(obj(body, "response_format"), "json_schema"), "schema"), "properties")["operation"] != nil {
			writeJSON(w, 200, M{"choices": []M{{"message": M{"content": `{"operation":"none","workflow_id":"","name":"","request":"","questions":[]}`}, "finish_reason": "stop"}}})
			return
		}
		if obj(body, "response_format")["type"] == "json_schema" {
			writeJSON(w, 200, M{"choices": []M{{"message": M{"content": `{"reference_ids":[],"search_queries":[]}`}, "finish_reason": "stop"}}})
			return
		}
		requests <- boolean(body, "stream")
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Первый \"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ответ\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "sample"}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Нейтральный вопрос"}, 202).(map[string]any))
	finished := make(chan bool, 1)
	go func() { finished <- s.processChat(context.Background()) }()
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
		line := strings.TrimPrefix(scanner.Text(), "data: ")
		if line == "" {
			continue
		}
		var update M
		if err := json.Unmarshal([]byte(line), &update); err != nil {
			t.Fatal(err)
		}
		stages = append(stages, str(update, "stage"))
		if str(update, "partial_answer") == "Первый " {
			steps, ok := update["steps"].([]any)
			if !ok || len(steps) < 4 {
				t.Fatalf("search progress missing: %v", update["steps"])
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
	if streaming := <-requests; !streaming {
		t.Fatal("model did not receive stream=true")
	}
	close(release)
	if !<-finished {
		t.Fatal("chat did not complete")
	}
	seenFinal := false
	for scanner.Scan() {
		line := strings.TrimPrefix(scanner.Text(), "data: ")
		if line == "" {
			continue
		}
		var update M
		if err := json.Unmarshal([]byte(line), &update); err != nil {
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
