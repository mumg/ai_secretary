package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatModelWaitBacksOffOnlyForConsecutiveOutages(t *testing.T) {
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	operation := M{}
	delays := []int{}
	for attempt := 1; attempt <= 7; attempt++ {
		wait, delay, expired := chatModelWaitNext(operation, attempt, now)
		if expired {
			t.Fatal("short outage expired the wait window")
		}
		delays = append(delays, int(delay/time.Second))
		operation = M{"model_wait": wait}
	}
	if want := []int{30, 60, 120, 240, 480, 900, 900}; string(workflowJSON(delays)) != string(workflowJSON(want)) {
		t.Fatal("unexpected backoff", delays)
	}
	if wait, _, _ := chatModelWaitNext(operation, 12, now); num(wait, "count") != 1 {
		t.Fatal("a successful turn between outages did not start a new window")
	}
	if _, _, expired := chatModelWaitNext(operation, 8, now.Add(chatModelWaitWindow)); !expired {
		t.Fatal("a long outage never paused the task")
	}
	live := M{"object_type": "chat", "mode": "live"}
	if !chatModelUnavailable(live, &llmFailure{message: "Модель вернула HTTP 429", unavailable: true}) {
		t.Fatal("an overloaded model was not treated as an outage")
	}
	for _, err := range []error{&llmFailure{message: "Превышено время ожидания ответа модели", unavailable: true}, &llmFailure{message: "Модель вернула HTTP 400", terminal: true}, &llmFailure{message: "Ответ модели не является JSON"}} {
		if chatModelUnavailable(live, err) {
			t.Fatal("a possibly deterministic failure waits for hours", err)
		}
	}
	if chatModelUnavailable(M{"object_type": "chat", "mode": "live", "parent_id": newID()}, &llmFailure{unavailable: true}) {
		t.Fatal("a child tool run inherited the chat outage wait")
	}
}

func TestChatPlannerOutageKeepsTaskInsteadOfFailing(t *testing.T) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return M{"understanding": M{"goal": "Ответить на вымышленный вопрос", "completion_criteria": []string{"Ответ дан"}, "scope": []string{"Только вымышленный вопрос"}}, "plan": []string{}, "current_step": "Ответить", "action": "answer", "answer": "Вымышленный ответ", "completion": M{"status": "achieved", "basis": "Ответ сформулирован"}}
	})
	var upstream string
	policyJob(t, s, func(q *request) { upstream = str(obj(q.settings(), "llm"), "base_url") })
	var outages atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method == "POST" && strings.Contains(string(body), "pipeline_phase") && outages.Load() < 5 {
			outages.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		forward, _ := http.NewRequest(r.Method, upstream+r.URL.Path, bytes.NewReader(body))
		forward.Header = r.Header.Clone()
		response, err := http.DefaultClient.Do(forward)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer response.Body.Close()
		for key, values := range response.Header {
			w.Header()[key] = values
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	}))
	t.Cleanup(proxy.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": proxy.URL, "model": "synthetic-chat-manager", "context_length": 131072}}}, 200)

	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Ответь на вымышленный вопрос"}, 202).(map[string]any))
	s.processChat(context.Background())
	for i := 0; i < 40 && outages.Load() < 5; i++ {
		policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state IN ('RETRY','WAITING_TIME','WAITING_CHILDREN')`)
		s.processWorkflowStep(context.Background(), "")
	}
	if outages.Load() < 5 {
		t.Fatal("fixture did not reach the planner outage", outages.Load())
	}
	policyJob(t, s, func(q *request) {
		row := q.get("chat_requests", turn["id"])
		if row["status"] == "FAILED" {
			t.Fatal("a model outage longer than three attempts failed the task", row["error"])
		}
		waiting := q.wfRows(`SELECT s.operation FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE r.object_id=$1 AND s.state='RETRY'`, str(turn, "id"))
		if len(waiting) != 1 || num(obj(obj(waiting[0], "operation"), "model_wait"), "count") < 4 {
			t.Fatal("outage wait state was not retained on the step", workflowJSON(waiting))
		}
	})
	pumpUntil := func() M {
		for i := 0; i < 40; i++ {
			policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state IN ('RETRY','WAITING_TIME','WAITING_CHILDREN')`)
			if !s.processWorkflowStep(context.Background(), "") {
				break
			}
		}
		return M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	}
	if row := pumpUntil(); row["status"] != "COMPLETED" {
		t.Fatal("the task did not continue after the model recovered", row["status"], row["error"])
	}
}

func TestPlannerResponseRecoversWrappedJSONAndExplainsBrokenJSON(t *testing.T) {
	object := `{"category":"tools"}`
	for _, wrapped := range []string{"<think>рассуждение {черновик}</think>\n" + object, "Вот решение:\n" + object + "\nГотово."} {
		extracted, problem := llmJSONObject(wrapped)
		if problem != "" || extracted != object {
			t.Fatal("single wrapped object was not recovered", wrapped, problem)
		}
	}
	if _, problem := llmJSONObject(object + "\n" + object); problem == "" {
		t.Fatal("two objects were silently merged into one decision")
	}
	if extracted, problem := llmJSONObject(`{"text":"скобка } и кавычка \" внутри"}`); problem != "" || !json.Valid([]byte(extracted)) {
		t.Fatal("string content broke object boundaries", problem)
	}
	_, err := parseLLMContent(`{"action":"batch","calls":[{"tool_id":"core.chat_context.save","arguments":{"title":"`, "ChatStepPlan")
	var failure *llmFailure
	if !errors.As(err, &failure) || failure.invalidDecision == nil || !strings.Contains(failure.message, "не завершён") {
		t.Fatal("broken planner JSON was not returned to the planner with its reason", err)
	}
	if _, err = parseLLMContent("not json", "ChatCompaction"); err == nil || errors.As(err, &failure) && failure.invalidDecision != nil {
		t.Fatal("non-planner schema accepted prose or produced a planner decision", err)
	}
}

func TestChatContextShortensRequestOnlyAfterOptionalTools(t *testing.T) {
	request := "Подготовь вымышленный отчёт. " + strings.Repeat("Обязательное условие вымышленного поручения. ", 100) + "Финальный маркер GOAL-731."
	tools := []M{{"id": "core.tools.search", "instructions": "Search tools"}}
	for i := 0; i < 6; i++ {
		tools = append(tools, M{"id": "synthetic.optional_" + string(rune('a'+i)), "instructions": strings.Repeat("Необязательный контракт. ", 400)})
	}
	packed, err := packChatInput(M{"user_request": request, "tools": tools}, "Instruction", nil, 8192, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if packed["user_request"] != request || boolean(packed, "user_request_truncated") {
		t.Fatal("the request was shortened while optional tool contracts could be dropped")
	}
	if !boolean(packed, "catalog_partial") {
		t.Fatal("fixture did not require dropping optional tools")
	}
	tight, err := packChatInput(M{"user_request": request + strings.Repeat(" Дополнение.", 2000), "tools": tools}, "Instruction", nil, 4096, 512)
	if err != nil {
		t.Fatal(err)
	}
	w := obj(tight, "context_window")
	if !boolean(tight, "user_request_truncated") || num(w, "input_tokens_estimated")+num(w, "output_tokens_reserved") > num(w, "context_tokens") {
		t.Fatal("an oversized request did not fit by the remaining excess")
	}
	if text := str(tight, "user_request"); !strings.Contains(text, "GOAL-731") && !strings.Contains(text, "Дополнение") || len(text) < 1000 {
		t.Fatal("the request was shortened far below the available budget", len(text))
	}
}
