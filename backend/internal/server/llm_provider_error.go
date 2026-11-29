package server

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

// Inspect only error-envelope fields, never echoed requests, metadata or model
// output. Structured codes take priority over wording. The bounded raw response
// stays local; only fixed classification labels leave this function.
const llmProviderErrorLimit = 64 << 10

var contextRefusalText = regexp.MustCompile(
	`(?i)maximum context (?:length|window|size)|` +
		`(?:context (?:length|window|size|limit)|maximum context|\bnum_ctx\b|\bn_ctx\b).{0,180}(?:exceed|too (?:long|large|small)|greater|longer|not enough|insufficient|maximum|limit|only|shorter)|` +
		`(?:exceed\w*|greater|longer|insufficient|not enough).{0,180}(?:context (?:length|window|size|limit)|\bn_ctx\b)|` +
		`(?:prompt|input|input sequence|input token count) (?:is )?too (?:long|large)|` +
		`input length.{0,100}exceed|\x60inputs\x60 must have less than \d+ tokens|` +
		`\x60inputs\x60 tokens \+ \x60max_new_tokens\x60 must be <=`)

func llmProviderError(body io.Reader) (diagnostic string, message string) {
	raw, _ := io.ReadAll(io.LimitReader(body, llmProviderErrorLimit+1))
	if len(raw) > llmProviderErrorLimit {
		// A truncated JSON document may contain echoed input rather than the
		// actual error. Do not guess from arbitrary request content.
		return "request_rejected", ""
	}
	text := strings.TrimSpace(strings.ToValidUTF8(string(raw), " "))
	if text == "" {
		return "", ""
	}
	var parsed M
	codes, messages := []string{}, []string{}
	if json.Unmarshal(raw, &parsed) == nil && parsed != nil {
		var inspect func(M, int)
		inspect = func(envelope M, depth int) {
			if depth > 4 {
				return
			}
			for _, key := range []string{"code", "type", "error_type"} {
				if code := str(envelope, key); code != "" {
					codes = append(codes, strings.ToLower(code))
				}
			}
			for _, key := range []string{"message", "error", "detail"} {
				if value := str(envelope, key); value != "" {
					messages = append(messages, value)
				} else if nested := obj(envelope, key); len(nested) > 0 {
					inspect(nested, depth+1)
				}
			}
		}
		inspect(parsed, 0)
	} else if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") || strings.HasPrefix(text, "<") {
		return "request_rejected", ""
	} else {
		messages = append(messages, text)
	}
	for _, code := range codes {
		switch code {
		case "rate_limit_exceeded", "rate_limit_error", "tokens", "insufficient_quota", "quota_exceeded", "resource_exhausted", "authentication_error", "invalid_api_key", "permission_denied", "permission_error", "billing_error", "out_of_memory", "cuda_out_of_memory", "server_overloaded", "overloaded_error":
			return "request_rejected", ""
		}
	}
	for _, code := range codes {
		switch code {
		case "context_length_exceeded", "exceed_context_size_error", "context_window_exceeded", "context_limit_exceeded":
			return "context_limit", "запрос превышает ограничения модели"
		}
	}
	lower := strings.ToLower(clean(strings.Join(messages, " ")))
	switch {
	case strings.Contains(lower, "xml syntax error") && (strings.Contains(lower, "</function>") || strings.Contains(lower, "</tool_call>")):
		return "unexpected_tool_call", "модель вернула некорректный нативный вызов инструмента"
	case strings.Contains(lower, "fatal exception") || strings.Contains(lower, "backend generation thread"):
		return "generation_backend_failure", "ошибка движка генерации на стороне модели"
	case strings.Contains(lower, "out of memory") || strings.Contains(lower, "rate limit") || strings.Contains(lower, "tokens per minute") || strings.Contains(lower, "tokens per day") || strings.Contains(lower, "quota"):
		return "request_rejected", ""
	case strings.Contains(lower, "failed to parse grammar") ||
		strings.Contains(lower, "failed to transform json schema into a grammar") ||
		strings.Contains(lower, "structured output") && strings.Contains(lower, "backend"):
		return "unsupported_response_schema", "модель не смогла обработать грамматику структурированного ответа"
	case strings.Contains(lower, "invalid schema") && (strings.Contains(lower, "response_format") || strings.Contains(lower, "json_schema")):
		return "invalid_response_schema", "API отклонил формат схемы структурированного ответа"
	case strings.Contains(lower, "response_format") || strings.Contains(lower, "json_schema") || strings.Contains(lower, "json schema"):
		return "unsupported_response_schema", "модель не поддерживает схему структурированного ответа"
	case contextRefusalText.MatchString(lower):
		return "context_limit", "запрос превышает ограничения модели"
	}
	return "request_rejected", ""
}
