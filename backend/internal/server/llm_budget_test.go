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
)

func TestGenericTokenCount(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"", 0}, {"hello", 2}, {"контекст", 4}, {"123456789", 3}, {"{}[]:,", 6},
		{"中文", 4}, {"🙂", 4}, {"a\nb", 3}, {strings.Repeat(" ", 100), 25},
	} {
		if got := genericTokenCount(tc.text); got != tc.want {
			t.Errorf("%q: got %d, want %d", tc.text, got, tc.want)
		}
	}
	plain, _ := llmInputEstimate([]M{{"role": "user", "content": "sample"}}, nil)
	full, _ := llmInputEstimate([]M{{"role": "system", "content": strings.Repeat("Правило ", 100)}, {"role": "user", "content": "sample"}}, json.RawMessage(`{"type":"object","properties":{"summary":{"type":"string"}}}`))
	if full <= plain {
		t.Fatal("system instructions/schema were not counted")
	}
}

func TestChooseLLMContext(t *testing.T) {
	if got, err := chooseLLMContext(1000, 1, 16384, 131072); err != nil || got != 16384 {
		t.Fatal(got, err)
	}
	_, err := chooseLLMContext(20000, 1, 16384, 131072)
	if !documentOverflowError(err) {
		t.Fatal("built-in allocation must remain fixed", err)
	}
}
func TestLLMBudgetProviderLimits(t *testing.T) {
	q := &request{server: &Server{}}
	for _, provider := range []string{"ollama", "openai_compatible", "lmstudio"} {
		cfg := M{"provider": provider, "context_length": 4096, "max_context_length": 8192, "context_mode": "maximum"}
		effective, err := q.budgetLLM(context.Background(), cfg, []M{{"content": strings.Repeat("large ", 100000)}}, nil, 0)
		if err != nil || num(effective, "context_length") != 4096 || num(effective, "effective_output_tokens") != 0 {
			t.Fatal("client imposed a remote allocation or generation limit", effective, err)
		}
	}
	cfg := M{"provider": "llama_cpp", "context_length": 4096}
	if _, err := q.budgetLLM(context.Background(), cfg, []M{{"content": strings.Repeat("large ", 100000)}}, nil, 0); !documentOverflowError(err) {
		t.Fatal("built-in overflow must use chunk recovery", err)
	}
}
func TestLLMBudgetMissingMetadataAndCalibration(t *testing.T) {
	s := &Server{}
	q := &request{server: s}
	cfg := M{"provider": "ollama", "context_length": 4096}
	messages := []M{{"content": strings.Repeat("x", 10000)}}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.budgetLLM(cancelled, cfg, messages, nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.observeLLMTokens(cfg, "", "", []M{{"content": "small"}}, nil, M{"prompt_eval_count": 1000})
	if _, err := q.budgetLLM(context.Background(), cfg, messages, nil, 0); err != nil {
		t.Fatal("calibration changed server-owned context", err)
	}
}

func TestLLMAutoContextLongMessage(t *testing.T) {
	s := testServer(t)
	input := strings.Repeat("Обсудили переход внутреннего сервиса на новый интерфейс. ", 800)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			writeJSON(w, 200, M{"model_info": M{"general.architecture": "sample", "sample.context_length": float64(131072)}})
			return
		}
		if r.URL.Path != "/api/chat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		calls++
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		options := obj(payload, "options")
		if options["num_ctx"] != nil || num(options, "num_predict") != -1 || payload["truncate"] != false || payload["shift"] != false {
			t.Errorf("answer lacks reserved context: %v", options)
		}
		messages := payload["messages"].([]any)
		if !strings.Contains(str(M(messages[len(messages)-1].(map[string]any)), "content"), input) {
			t.Error("input was truncated")
		}
		writeJSON(w, 200, M{"message": M{"content": `{"summary":"Сервис переводится на новый интерфейс.","thread_summary":"Обсудили переход сервиса."}`}, "done": true, "done_reason": "stop", "prompt_eval_count": float64(16322), "eval_count": float64(100)})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"connection_id": "default", "settings": M{"max_output_tokens": float64(16384)}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		answer := must(q.llm("Analyze", M{"body": input}, "AnalysisResult", nil, "message_analysis"))
		if str(answer, "summary") == "" {
			t.Error("no completed result")
		}
		return true
	})
	if err != nil || calls != 1 {
		t.Fatalf("analysis did not complete in one generation: calls=%d err=%v", calls, err)
	}

	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"connection_id": "default", "settings": M{"max_output_tokens": 16384, "max_context_length": 16384}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Analyze", M{"body": input}, "AnalysisResult", nil, "message_analysis"))
		return true
	})
	if err != nil || calls != 2 {
		t.Fatalf("legacy ceiling changed server-owned context: calls=%d err=%v", calls, err)
	}
}

func TestLLMContextLimitOutcome(t *testing.T) {
	_, err := chooseLLMContext(32000, 16384, 32768, 32768)
	if err == nil || llmOutcome(err) != "context_limit" || llmOutcome(fmt.Errorf("analysis: %w", err)) != "context_limit" {
		t.Fatalf("context overflow mislabeled: %v", err)
	}
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.terminal {
		t.Fatal("deterministic context overflow must not retry unchanged input")
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&llmFailure{contextLimit: true, message: "Модель вернула HTTP 400"}, "context_limit"},
		{&llmFailure{tokenLimit: true}, "token_limit"},
		{errors.New("invalid JSON"), "invalid_response"},
	} {
		if got := llmOutcome(tc.err); got != tc.want {
			t.Fatalf("got %s, want %s", got, tc.want)
		}
	}
}

func TestLLMServerOwnedContextAndUnlimitedOutput(t *testing.T) {
	q := &request{server: &Server{}}
	for _, provider := range []string{"openai", "ollama", "llama_cpp"} {
		for _, mode := range []string{"auto", "maximum"} {
			cfg := M{"provider": provider, "context_mode": mode, "context_length": 16384, "max_context_length": 131072}
			effective, err := q.budgetLLM(context.Background(), cfg, []M{{"content": "Synthetic transcript"}}, nil, 0)
			if err != nil || num(effective, "context_length") != 16384 {
				t.Fatal("context resized", effective, err)
			}
		}
	}
}
func TestLLMMeetingPreservesServerContext(t *testing.T) {
	s := testServer(t)
	calls, probes := 0, 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			probes++
			writeJSON(w, 200, M{"model_info": M{"general.architecture": "synthetic", "synthetic.context_length": 65536}})
			return
		}
		calls++
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		options := obj(payload, "options")
		if options["num_ctx"] != nil || num(options, "num_predict") != -1 {
			t.Errorf("meeting resized server context: %v", options)
		}
		writeJSON(w, 200, M{"done": true, "message": M{"content": "Synthetic meeting summary"}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		must(q.llm("Summarize", "Synthetic transcript", "", nil, "meeting_summary"))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Analyze", M{"event_type": "meeting_transcript", "body": "Synthetic transcript"}, "", nil, "message_analysis"))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Continue", M{"original_input": M{"event_type": "meeting_transcript", "body": "Synthetic transcript"}, "generated_tail": "Synthetic prefix"}, "", nil, "message_analysis"))
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/meeting_summary", M{"connection_id": "default", "settings": M{"context_mode": "auto"}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Summarize", "Synthetic transcript", "", nil, "meeting_summary"))
		return true
	})
	if err != nil || calls != 4 || probes != 0 {
		t.Fatal("meeting context default, metadata cache or explicit override not applied", err, calls, probes)
	}
}

func TestLLMInputEstimateCountsPromptInsteadOfTransportEscapes(t *testing.T) {
	body := strings.Repeat("{\"technology\":\"DemoRuntime\",\"version\":\"3.2\",\"note\":\"Учебные данные\\n\"}\n", 100)
	schema := json.RawMessage(`{"type":"object","properties":{"answer":{"type":"string"}}}`)
	tokens, size := llmInputEstimate([]M{{"role": "user", "content": body}}, schema)
	// The model receives the content string. JSON transport escaping of that
	// string does not add quotes, slashes or Unicode escapes to the prompt.
	metadata := `{"role":"user"}`
	pieces := genericTokenCount(body) + genericTokenCount(metadata) + genericTokenCount(string(schema))
	if tokens != (pieces*5+3)/4+512 || size != len(body)+len(metadata)+len(schema) {
		t.Fatal("transport escaping inflated the model-visible budget", tokens, size)
	}
}
