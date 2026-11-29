package server

import (
	"strings"
	"testing"
)

// Провайдер возвращает причину отказа в теле HTTP 4xx. Раньше тело
// отбрасывалось и в журнале оставалось только «Модель вернула HTTP 400»,
// из-за чего детерминированный отказ восемь раз повторялся без диагноза.
func TestLLMProviderErrorClassification(t *testing.T) {
	cases := []struct {
		name           string
		body           string
		wantClassified string
		wantDiagnostic string
	}{
		{"OpenAI-совместимый контекст", `{"error":{"message":"This model's maximum context length is 8192 tokens. However, you requested 51000 tokens.","type":"invalid_request_error"}}`, "запрос превышает ограничения модели", "context_limit"},
		{"Ollama num_ctx", `{"error":"input length exceeds context length"}`, "запрос превышает ограничения модели", "context_limit"},
		{"неподдерживаемая схема ответа", `{"error":{"message":"response_format json_schema is not supported"}}`, "модель не поддерживает схему структурированного ответа", "unsupported_response_schema"},
		{"неверная схема запроса", `{"error":{"message":"Invalid schema for response_format 'response': schema must have type 'object' and not have 'anyOf' at the top level."}}`, "API отклонил формат схемы структурированного ответа", "invalid_response_schema"},
		{"ошибка компиляции грамматики", `{"error":"{\"error\":{\"code\":400,\"message\":\"Failed to initialize samplers: failed to parse grammar\",\"type\":\"invalid_request_error\"}}"}`, "модель не смогла обработать грамматику структурированного ответа", "unsupported_response_schema"},
		{"конфликт компиляторов vLLM", `{"error":{"message":"Structured output processing only supports one backend per engine.","type":"BadRequestError","code":400}}`, "модель не смогла обработать грамматику структурированного ответа", "unsupported_response_schema"},
		{"неизвестная причина", `{"error":{"message":"bad request"}}`, "", "request_rejected"},
		{"пустое тело", ``, "", ""},
		{"мусор", `not json at all`, "", "request_rejected"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diagnostic, classified := llmProviderError(strings.NewReader(tc.body))
			if classified != tc.wantClassified {
				t.Fatalf("classified = %q, want %q", classified, tc.wantClassified)
			}
			if tc.wantDiagnostic != "" && !strings.Contains(diagnostic, tc.wantDiagnostic) {
				t.Fatalf("diagnostic %q does not contain %q", diagnostic, tc.wantDiagnostic)
			}
			if len([]rune(diagnostic)) > 201 {
				t.Fatalf("diagnostic not bounded: %d runes", len([]rune(diagnostic)))
			}
			if strings.ContainsAny(diagnostic, "\n\t\r\x00") {
				t.Fatalf("diagnostic contains control characters: %q", diagnostic)
			}
		})
	}
}

func TestLLMProviderErrorBoundsOversizedBody(t *testing.T) {
	huge := strings.Repeat("x", 100<<10) + " context length "
	diagnostic, classified := llmProviderError(strings.NewReader(huge))
	if len([]rune(diagnostic)) > 201 {
		t.Fatalf("diagnostic not bounded: %d runes", len([]rune(diagnostic)))
	}
	if classified != "запрос превышает ограничения модели" && classified != "" {
		t.Fatalf("unexpected classification %q", classified)
	}
}

func TestLLMProviderErrorDoesNotExposeResponseData(t *testing.T) {
	for _, body := range []string{`{"error":"context length exceeded: fictional-private-content"}`, `{"error":"response_format invalid: fictional-private-content"}`, `{"error":"fictional-private-content"}`} {
		diagnostic, message := llmProviderError(strings.NewReader(body))
		if strings.Contains(diagnostic+message, "fictional-private-content") {
			t.Fatal("provider content leaked")
		}
	}
}

func TestProviderContextErrorEnvelopes(t *testing.T) {
	positive := map[string]string{
		"ollama-available-context": `{"error":"request (428070 tokens) exceeds the available context size (262144 tokens), try increasing it"}`,
		"ollama-input-length":      `{"error":"the input length exceeds the context length"}`,
		"openai-code":              `{"error":{"code":"context_length_exceeded","type":"invalid_request_error","message":"Synthetic localized refusal"}}`,
		"llama-cpp-type":           `{"error":{"code":400,"type":"exceed_context_size_error","message":"Synthetic localized refusal"}}`,
		"lmstudio-n-keep":          `{"error":{"message":"The number of tokens to keep from the initial prompt is greater than the context length (n_keep: 9000 >= n_ctx: 4096)."}}`,
		"vllm":                     `{"error":{"type":"BadRequestError","code":400,"message":"This model's maximum context length is 8192 tokens; the prompt exceeds this limit."}}`,
		"sglang":                   `{"error":{"message":"The input (9000 tokens) is longer than the model's context length (4096 tokens)."}}`,
		"tgi-input":                "{\"error\":\"`inputs` must have less than 4096 tokens. Given: 9000\",\"error_type\":\"validation\"}",
		"tgi-total":                "{\"error\":\"`inputs` tokens + `max_new_tokens` must be <= 4096. Given: 9000 `inputs` tokens and 256 `max_new_tokens`\",\"error_type\":\"validation\"}",
		"proxy-detail":             `{"detail":{"error":{"type":"exceed_context_size_error","message":"Synthetic refusal"}}}`,
		"top-level-stream-code":    `{"error":"Synthetic localized refusal","code":"context_length_exceeded"}`,
		"plain-text":               "Prompt is too long for this model",
		"long-message-before-code": `{"error":{"message":"` + strings.Repeat("x", 4096) + `","code":"context_length_exceeded"}}`,
	}
	for name, body := range positive {
		t.Run(name, func(t *testing.T) {
			kind, message := llmProviderError(strings.NewReader(body))
			if kind != "context_limit" || message != "запрос превышает ограничения модели" {
				t.Fatalf("context refusal not normalized: %s %s", kind, message)
			}
		})
	}
	negative := map[string]string{
		"quota-code":       `{"error":{"code":"insufficient_quota","message":"Too many tokens; context length exceeded"}}`,
		"rate-type":        `{"error":{"type":"rate_limit_error","message":"Input too large for tokens per minute quota"}}`,
		"rate-text":        `{"error":"Too many tokens per minute; context length is 8192"}`,
		"memory":           `{"error":"CUDA out of memory while allocating context length 262144"}`,
		"body-size":        `{"error":"Request body too large"}`,
		"output-limit":     `{"error":{"message":"max_tokens must be at most 4096","param":"max_tokens"}}`,
		"truncated-output": `{"choices":[{"finish_reason":"length"}]}`,
		"echoed-input":     `{"error":{"message":"Invalid temperature"},"request":{"body":"maximum context length exceeded"}}`,
		"echoed-metadata":  `{"error":{"message":"Invalid temperature","metadata":{"code":"context_length_exceeded"}}}`,
		"invalid-schema":   `{"error":"json_schema contains an unsupported property context_length"}`,
		"html-proxy":       `<html><body>Unavailable; echoed prompt: context length exceeded</body></html>`,
		"oversized-json":   `{"error":"` + strings.Repeat("x", llmProviderErrorLimit) + ` context length exceeded"}`,
	}
	for name, body := range negative {
		t.Run(name, func(t *testing.T) {
			kind, _ := llmProviderError(strings.NewReader(body))
			if kind == "context_limit" {
				t.Fatal("unrelated error triggered document splitting")
			}
		})
	}
}
