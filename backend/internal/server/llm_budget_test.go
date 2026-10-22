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
	for _, tc := range []struct{ input, output, current, limit, want int }{
		{1000, 8192, 16384, 65536, 16384}, {16322 + 512, 8192, 16384, 65536, 32768},
		{16322 + 512, 16384, 16384, 65536, 65536}, {28000, 8192, 16384, 40000, 40000},
	} {
		got, err := chooseLLMContext(tc.input, tc.output, tc.current, tc.limit)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %d %v", tc, got, err)
		}
	}
	_, err := chooseLLMContext(16322, 8192, 16384, 16384)
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.terminal || failure.tokenLimit {
		t.Fatalf("oversize input must stop deterministic retries: %v", err)
	}
}

func TestLLMBudgetProviderLimits(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/show" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		writeJSON(w, 200, M{"model_info": M{"general.architecture": "sample", "sample.context_length": float64(32768)}})
	}))
	defer upstream.Close()
	q := &request{server: &Server{}}
	cfg := M{"provider": "ollama", "base_url": upstream.URL, "model": "sample", "context_length": float64(16384)}
	messages := []M{{"role": "user", "content": strings.Repeat("Контекст обработки. ", 900)}}
	for i := 0; i < 2; i++ {
		effective, err := q.budgetLLM(context.Background(), cfg, messages, nil, 8192)
		if err != nil || num(effective, "context_length") != 32768 {
			t.Fatalf("budget: %v %v", effective, err)
		}
	}
	if calls != 1 {
		t.Fatalf("model metadata should be cached: %d calls", calls)
	}
	cfg["max_context_length"] = float64(16384)
	if _, err := q.budgetLLM(context.Background(), cfg, messages, nil, 8192); err == nil {
		t.Fatal("ignored user ceiling")
	}
	cfg["provider"] = "openai_compatible"
	if _, err := q.budgetLLM(context.Background(), cfg, messages, nil, 8192); err != nil {
		t.Fatal("estimated tokenizer rejected an externally managed model")
	}
	if calls != 1 {
		t.Fatal("sent Ollama probe to incompatible provider")
	}
}

func TestLLMBudgetMissingMetadataAndCalibration(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	defer upstream.Close()
	s := &Server{}
	q := &request{server: s}
	cfg := M{"provider": "ollama", "base_url": upstream.URL, "model": "sample", "context_length": float64(4096)}
	messages := []M{{"role": "user", "content": strings.Repeat("x", 10000)}}
	_, err := q.budgetLLM(context.Background(), cfg, messages, nil, 2048)
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.unavailable || failure.terminal {
		t.Fatalf("missing model metadata must remain recoverable: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := q.budgetLLM(cancelled, cfg, messages, nil, 2048); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	short := []M{{"role": "user", "content": "small"}}
	s.observeLLMTokens(cfg, short, nil, M{"prompt_eval_count": float64(1000), "eval_count": float64(30)})
	if _, err := q.budgetLLM(context.Background(), cfg, messages, nil, 2048); err == nil {
		t.Fatal("calibration must preserve overflow protection")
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
		if num(options, "num_ctx") <= 16384 || num(options, "num_predict") != -1 {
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
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"steps": []any{}, "settings": M{"max_output_tokens": float64(16384)}}, 200)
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

	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/message_analysis", M{"steps": []any{}, "settings": M{"max_output_tokens": 16384, "max_context_length": 16384}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Analyze", M{"body": input}, "AnalysisResult", nil, "message_analysis"))
		return true
	})
	var failure *llmFailure
	if !errors.As(err, &failure) || !failure.terminal || calls != 1 {
		t.Fatalf("overflow reached generation or remained retryable: calls=%d err=%v", calls, err)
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

func TestLLMAutomaticOutputAndMaximumContext(t *testing.T) {
	q := &request{server: &Server{}}
	messages := []M{{"role": "user", "content": "Synthetic transcript"}}
	input, _ := llmInputEstimate(messages, nil)
	for _, tc := range []struct {
		provider, mode string
		ceiling        int
		want           int
	}{
		{"openai", "maximum", 131072, 16384}, {"llama_cpp", "maximum", 131072, 131072}, {"llama_cpp", "maximum", 32768, 32768}, {"llama_cpp", "auto", 131072, 16384},
	} {
		cfg := M{"provider": tc.provider, "context_mode": tc.mode, "context_length": 16384, "max_context_length": tc.ceiling}
		effective, err := q.budgetLLM(context.Background(), cfg, messages, nil, 0)
		if err != nil || num(effective, "context_length") != float64(tc.want) || (tc.provider != "openai" && num(effective, "effective_output_tokens") != float64(tc.want-input)) {
			t.Fatalf("%+v: %v %v", tc, effective, err)
		}
		explicit, err := q.budgetLLM(context.Background(), cfg, messages, nil, 1024)
		if err != nil || (tc.provider != "openai" && num(explicit, "effective_output_tokens") != 1024) {
			t.Fatal("explicit output limit changed", explicit, err)
		}
	}
}
func TestLLMMeetingDefaultsToMaximumContext(t *testing.T) {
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
		want := 65536
		if calls == 4 {
			want = 16384
		}
		if num(options, "num_ctx") != float64(want) || num(options, "num_predict") != -1 {
			t.Errorf("meeting did not receive maximum context and remaining output: %v", options)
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
	call(t, s, "PUT", "/api/v1/admin/llm/analysis-types/meeting_summary", M{"steps": []any{}, "settings": M{"context_mode": "auto"}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		must(q.llm("Summarize", "Synthetic transcript", "", nil, "meeting_summary"))
		return true
	})
	if err != nil || calls != 4 || probes != 1 {
		t.Fatal("meeting context default, metadata cache or explicit override not applied", err, calls, probes)
	}
}
