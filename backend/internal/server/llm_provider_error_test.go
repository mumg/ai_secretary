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
