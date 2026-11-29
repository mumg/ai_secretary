package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLLMContextRefusalCounts(t *testing.T) {
	vllm := `{"object":"error","message":"This model's maximum context length is 196608 tokens. However, your prompt contains 249174 input tokens, which exceeds this limit even without any output tokens. Please reduce the length of the input prompt. (parameter=input_tokens, value=249174)","type":"BadRequestError","param":null,"code":400}`
	if window, prompt := llmContextRefusalCounts([]byte(vllm)); window != 196608 || prompt != 249174 {
		t.Fatal("the numbers of a vLLM refusal were not read", window, prompt)
	}
	openai := `{"error":{"message":"This model's maximum context length is 4097 tokens. However, you requested 5170 tokens (4070 in the messages, 1100 in the completion). Please reduce the length of the messages or completion.","type":"invalid_request_error","code":"context_length_exceeded"}}`
	if window, prompt := llmContextRefusalCounts([]byte(openai)); window != 4097 || prompt != 4070 {
		t.Fatal("the numbers of a completion refusal were not read", window, prompt)
	}
	plain := `{"error":{"message":"the request exceeds the available context size, try increasing it"}}`
	if window, prompt := llmContextRefusalCounts([]byte(plain)); window != 0 || prompt != 0 {
		t.Fatal("a refusal without numbers must not be guessed", window, prompt)
	}
	if window, prompt := llmContextRefusalCounts(nil); window != 0 || prompt != 0 {
		t.Fatal("an absent body has no numbers", window, prompt)
	}
}

// The estimate stays the measure of size; the exact counts of the server say
// how many estimated tokens one real token is worth.
func TestLLMTokenFitUsesExactCounts(t *testing.T) {
	s := &Server{}
	if fit := s.llmTokenFit("model", "request", "ChatStepPlan"); fit.ratio != 1 || fit.margin != 1 || fit.scope != "none" || fit.samples != 0 {
		t.Fatal("without counts the estimate is used as before", fit)
	}
	s.observeLLMPromptTokens("model", "request", "ChatStepPlan", 30000, 10000, 0)
	s.observeLLMPromptTokens("model", "request", "ChatStepPlan", 30000, 10000, 0)
	fit := s.llmTokenFit("model", "request", "ChatStepPlan")
	if fit.ratio != 3 || fit.samples != 1 || fit.scope != "request" || fit.margin != llmTokenRequestMargin1 {
		t.Fatal("a repeated usage frame counted as a second decision, or one decision got the margin of several", fit)
	}
	// A denser decision lowers the ratio; a sparser one does not raise it
	// above the latest decisions.
	s.observeLLMPromptTokens("model", "request", "ChatStepPlan", 28000, 10000, 0)
	if fit = s.llmTokenFit("model", "request", "ChatStepPlan"); fit.samples != 2 || fit.margin != llmTokenRequestMargin2 {
		t.Fatal("two earlier decisions did not get their margin", fit)
	}
	s.observeLLMPromptTokens("model", "request", "ChatStepPlan", 26000, 10000, 0)
	if fit = s.llmTokenFit("model", "request", "ChatStepPlan"); fit.samples != 3 || fit.margin != llmTokenRequestMargin {
		t.Fatal("three earlier decisions did not get their margin", fit)
	}
	for _, estimated := range []int{24000, 32000} {
		s.observeLLMPromptTokens("model", "request", "ChatStepPlan", estimated, 10000, 0)
	}
	if fit = s.llmTokenFit("model", "request", "ChatStepPlan"); fit.ratio != 2.4 || fit.samples != llmTokenRequestSamples || fit.margin != llmTokenRequestMargin {
		t.Fatal("the request is not priced by its latest decisions", fit)
	}
	// Another type of decision of the request has no counts of its own.
	if fit = s.llmTokenFit("model", "request", "ChatStepFinal"); fit.scope != "none" {
		t.Fatal("counts of another decision type were used", fit)
	}
	// Another request of the model is priced by the model's history, wider.
	if fit = s.llmTokenFit("model", "other", "ChatStepPlan"); fit.scope != "model" || fit.margin != llmTokenModelMargin || fit.ratio != 2.4 {
		t.Fatal("the model's history is not used for a new request", fit)
	}
	if fit = s.llmTokenFit("another-model", "request", "ChatStepPlan"); fit.scope != "none" {
		t.Fatal("counts of another model were used", fit)
	}
	// An estimate below the server's count packs less, never more.
	s.observeLLMPromptTokens("model", "request", "ChatGoalReview", 1000, 10000, 0)
	if fit = s.llmTokenFit("model", "request", "ChatGoalReview"); fit.ratio != llmTokenRatioFloor {
		t.Fatal("an estimate far below the count was not bounded", fit)
	}
	s.observeLLMPromptTokens("model", "request", "ChatIntent", 100000, 1000, 0)
	if fit = s.llmTokenFit("model", "request", "ChatIntent"); fit.ratio != llmTokenRatioCeiling {
		t.Fatal("an estimate far above the count was not bounded", fit)
	}
	// A count without a decision type is not kept.
	s.observeLLMPromptTokens("model", "request", "", 5000, 1000, 0)
	s.observeLLMPromptTokens("model", "request", "ChatIntent", 0, 1000, 0)
	if fit = s.llmTokenFit("model", "request", ""); fit.scope != "none" {
		t.Fatal("a count without a decision type was kept", fit)
	}
	// A server that reports only the uncached part of a prompt is not counted.
	s.observeLLMPromptTokens("model", "request", "ChatIntent", 100000, 1000, 100000)
	if _, n := llmTokenCalibrationFor(&s.llmTokenModels, "model").ratio("ChatIntent", llmTokenModelSamples, 0, time.Now()); n != 1 {
		t.Fatal("a sample without an estimate, or of an uncached part, was kept", n)
	}
}

func TestChatPackingIsPricedByServerCounts(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 1)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected model call %s %s", r.Method, r.URL.Path)
	}))
	t.Cleanup(model.Close)
	connection := M(call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic window", "provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-priced", "settings": M{"server_context_length": 65536}, "enabled": true}, 201).(map[string]any))
	policyJob(t, s, func(q *request) { q.selectDefaultLLMConnection(str(connection, "id"), false) })
	rows := []M{}
	for i := 0; i < 80; i++ {
		rows = append(rows, M{"tool_id": "synthetic.list", "status": "COMPLETED", "run_id": newID(), "result": M{"id": newID(), "text": strings.Repeat("Нейтральный результат инструмента. ", 60)}})
	}
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		cfg := q.llmConfig()
		decide := func() M {
			packed, _, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatStepPlan", Input: M{"user_request": "Подготовь синтетический отчёт.", "observations": rows}}, cfg, 2048)
			if err != nil {
				t.Fatal(err)
			}
			return obj(packed.(M), "context_window")
		}
		estimated := decide()
		usable := int(num(estimated, "context_tokens")) - int(num(estimated, "output_tokens_reserved"))
		if str(obj(estimated, "calibration"), "scope") != "none" || !boolean(estimated, "compacted") || int(num(estimated, "packing_tokens")) <= usable {
			t.Fatal("without counts the input is packed by the estimate", string(workflowJSON(estimated)))
		}
		// The server counted the same prompt at a third of the estimate.
		before := int(num(estimated, "input_tokens_before"))
		s.observeLLMPromptTokens(llmBudgetKey(cfg), str(q.workflowRun, "object_id"), "ChatStepPlan", before, before/3, 0)
		priced := decide()
		fit := obj(priced, "calibration")
		if str(fit, "scope") != "request" || math.Abs(num(fit, "ratio")-3) > 1e-3 || boolean(priced, "compacted") {
			t.Fatal("the input was not packed to the window priced by the server's count", string(workflowJSON(priced)))
		}
		// The response schema is priced the same in both: the difference is
		// the window's, priced by one earlier decision.
		want := int(float64(usable)*3/llmTokenRequestMargin1) - usable
		if got := int(num(priced, "packing_tokens")) - int(num(estimated, "packing_tokens")); got < want-10 || got > want+10 {
			t.Fatal("the budget was not priced by the ratio", got, want)
		}
		if predicted := int(num(priced, "input_tokens_predicted")); predicted <= 0 || predicted >= int(num(priced, "input_tokens_estimated")) {
			t.Fatal("the predicted count is not in real tokens", predicted, num(priced, "input_tokens_estimated"))
		}
	})
}

// A context refusal names its window and the exact count of the prompt it
// refused. The next pack is sized by that count instead of a halved window.
func TestChatContextRefusalIsRetriedByItsExactCount(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 1)
	const window = 65536
	var mutex sync.Mutex
	var estimates []int
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body, input M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		messages := workflowRecords(body["messages"])
		if err := json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input); err != nil || len(obj(input, "context_window")) == 0 {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"answer":"Синтетический ответ."}`}, "finish_reason": "stop"}}}))
			return
		}
		// This tokenizer counts three fifths more than the application's estimate.
		count := int(num(obj(input, "context_window"), "input_tokens_estimated")) * 8 / 5
		mutex.Lock()
		estimates = append(estimates, count)
		mutex.Unlock()
		if count > window-2048 {
			writeJSON(w, http.StatusBadRequest, M{"error": M{"message": fmt.Sprintf("This model's maximum context length is %d tokens. However, your prompt contains %d input tokens, which exceeds this limit even without any output tokens.", window, count), "type": "BadRequestError", "code": 400}})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": `{"answer":"Синтетический ответ."}`}, "finish_reason": "stop"}}}))
	}))
	t.Cleanup(model.Close)
	connection := M(call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic refusing server", "provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-priced", "settings": M{"server_context_length": window}, "enabled": true}, 201).(map[string]any))
	policyJob(t, s, func(q *request) { q.selectDefaultLLMConnection(str(connection, "id"), false) })
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		cfg := q.llmConfig()
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Prompt: "Синтетическая инструкция.", Input: M{"user_request": strings.Repeat("Обязательное условие вымышленного поручения. ", 3000)}})
		if err != nil || !strings.Contains(str(result, "answer"), "Синтетический ответ") {
			t.Fatal("the refusal was not followed by a fitting pack", err, result)
		}
		state, _ := s.llmChatBudgets.Load(llmBudgetKey(cfg))
		budget := M{}
		if state != nil {
			budget = state.(M)
		}
		if int(num(budget, "budget")) != window || str(budget, "source") != "provider_refusal" || !boolean(budget, "known") {
			t.Fatal("the window the server named was not kept", budget)
		}
		calibration, _ := s.llmTokenRequests.Load(str(q.workflowRun, "object_id") + "\n" + llmBudgetKey(cfg))
		if calibration == nil {
			t.Fatal("the refused prompt left no exact count")
		}
		if ratio, n := calibration.(*llmTokenCalibration).ratio("chat_tools", llmTokenRequestSamples, 0, time.Now()); n != 1 || ratio < 0.6 || ratio > 0.65 {
			t.Fatal("the count of the refused prompt was not kept next to its estimate", ratio, n)
		}
	})
	mutex.Lock()
	defer mutex.Unlock()
	if len(estimates) != 2 || estimates[1] >= estimates[0] || estimates[1] > window-2048 {
		t.Fatal("the prompt was not repacked once, by the count of the refusal", estimates)
	}
}
