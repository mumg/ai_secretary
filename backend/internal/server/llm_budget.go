package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"unicode"
	"unicode/utf8"
)

// Generic token accounting is intentionally independent of model vocabulary.
// It counts word pieces, short number groups, punctuation and non-alphabetic
// symbols. It is an estimate, not a claim to reproduce any provider tokenizer.
func genericTokenCount(text string) int {
	tokens, wordUnits, digits, spaces := 0, 0, 0, 0
	flushWord := func() { tokens += (wordUnits + 3) / 4; wordUnits = 0 }
	flushDigits := func() { tokens += (digits + 2) / 3; digits = 0 }
	for _, r := range text {
		if unicode.IsSpace(r) && r != '\n' && r != '\r' && r != '\t' {
			flushWord()
			flushDigits()
			spaces++
			continue
		}
		if spaces > 1 {
			tokens += (spaces + 3) / 4
		}
		spaces = 0
		switch {
		case unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
			flushDigits()
			if r <= unicode.MaxASCII {
				wordUnits++
			} else {
				wordUnits += 2
			}
		case unicode.IsMark(r):
			flushDigits()
			wordUnits += 4
		case unicode.IsDigit(r):
			flushWord()
			digits++
		default:
			flushWord()
			flushDigits()
			switch {
			case r == '\n' || r == '\r' || r == '\t':
				tokens++
			case unicode.IsSpace(r): // word separators are included in the piece estimate
			case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul):
				tokens += 2
			case unicode.IsPunct(r) || r <= unicode.MaxASCII:
				tokens++
			default:
				tokens += max(1, utf8.RuneLen(r)) // emoji and uncommon symbols
			}
		}
	}
	flushWord()
	flushDigits()
	if spaces > 1 {
		tokens += (spaces + 3) / 4
	}
	return tokens
}

// Include roles, all messages, attachments/context already assembled by the
// caller, and structured generation schema. Reserve 25% plus template overhead.
func llmInputEstimate(messages []M, schema json.RawMessage) (int, int) {
	size := len(schema)
	pieces := genericTokenCount(string(schema))
	for _, message := range messages {
		metadata := copyMap(message)
		delete(metadata, "content")
		encoded, _ := json.Marshal(metadata)
		size += len(encoded)
		pieces += genericTokenCount(string(encoded))
		if content, ok := message["content"].(string); ok {
			// Transport JSON escapes disappear before prompt tokenization.
			size += len(content)
			pieces += genericTokenCount(content)
		} else if message["content"] != nil {
			encoded, _ = json.Marshal(message["content"])
			size += len(encoded)
			pieces += genericTokenCount(string(encoded))
		}
	}
	return (pieces*5+3)/4 + 512, size
}

func llmBudgetKey(cfg M) string {
	return hash([]string{str(cfg, "provider"), str(cfg, "base_url"), str(cfg, "model"), str(cfg, "api_key")})
}

// Without a reported or configured window the budget still stops here. The
// installed application once followed one request to 774 thousand estimated
// tokens before the server refused.
const llmUnknownWindowCeiling = 131072

// A runner's context is an allocation setting, never a per-prompt budget.
func sharedLLMContext(cfg M) int {
	if n := int(num(cfg, "context_length")); n >= 4096 && n <= 131072 {
		return n
	}
	return 16384
}
func withSharedLLMContext(cfg M, size int) M {
	fixed := copyMap(cfg)
	fixed["context_length"] = size
	delete(fixed, "max_context_length")
	delete(fixed, "context_mode")
	return fixed
}
func isLLMContextSetting(key string) bool {
	return key == "context_length" || key == "max_context_length" || key == "context_mode" || key == "server_context_length"
}

func chooseLLMContext(input, output, current, ceiling int) (int, error) {
	chosen := min(current, ceiling)
	required := input + output
	if required > chosen {
		return 0, &llmFailure{terminal: true, contextLimit: true, message: fmt.Sprintf("Недостаточно общего контекста модели: оценка входа с запасом — %d токенов, резерв ответа — %d, настроено — %d. Документ будет обработан частями; контекст встроенной модели задаётся конфигурацией сервера.", input, output, chosen)}
	}
	return chosen, nil
}

func (q *request) budgetLLM(ctx context.Context, cfg M, messages []M, schema json.RawMessage, output int) (M, error) {
	input, size := llmInputEstimate(messages, schema)
	// Observed counts can increase conservatism for an unusual tokenizer. Never
	// use one short sample to reduce the fallback estimate for future documents.
	if value, ok := q.server.llmTokenRatios.Load(llmBudgetKey(cfg)); ok {
		input = max(input, int(math.Ceil(float64(size)*value.(float64)))+512)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	current := sharedLLMContext(cfg)
	// An estimate is not an authoritative tokenizer for a remote model. Never
	// reject its request or derive a tiny generation cap from that estimate.
	if !builtinLLMProvider(str(cfg, "provider")) {
		effective := copyMap(cfg)
		effective["context_length"] = current
		effective["effective_output_tokens"] = 0
		slog.Info("LLM token budget", "input_tokens_estimated", input, "context_owner", "model_server", "generation_limit", "provider_default", "count_method", "generic_tokenizer_with_margin")
		return effective, nil
	}
	if str(cfg, "provider") == "fastflowlm" && current > 16384 {
		return nil, &llmFailure{terminal: true, contextLimit: true, message: "Для Ryzen AI NPU задайте общий контекст модели не более 16384 токенов"}
	}
	reserve := max(1, output)
	chosen, err := chooseLLMContext(input, reserve, current, current)
	if err != nil {
		return nil, err
	}
	effective := copyMap(cfg)
	effective["context_length"] = chosen
	if output <= 0 {
		output = chosen - input
	}
	effective["effective_output_tokens"] = output
	slog.Info("LLM token budget", "input_tokens_estimated", input, "output_tokens_reserved", output, "context_tokens", chosen, "count_method", "generic_tokenizer_with_margin")
	return effective, nil
}

func (s *Server) observeLLMTokens(cfg M, request, decision string, messages []M, schema json.RawMessage, result M) {
	input, output := int(num(result, "prompt_eval_count")), int(num(result, "eval_count"))
	if usage := obj(result, "usage"); usage != nil {
		input, output = int(num(usage, "prompt_tokens")), int(num(usage, "completion_tokens"))
	}
	if input <= 0 {
		return
	}
	// The server counts the prompt, not the response schema sent beside it.
	estimated, size := llmInputEstimate(messages, nil)
	s.observeLLMPromptTokens(llmBudgetKey(cfg), request, decision, estimated, input, size)
	if size > 0 && input <= 1<<24 {
		ratio := float64(input) / float64(size)
		key := llmBudgetKey(cfg)
		for {
			old, ok := s.llmTokenRatios.LoadOrStore(key, ratio)
			if !ok || old.(float64) >= ratio || s.llmTokenRatios.CompareAndSwap(key, old, ratio) {
				break
			}
		}
	}
	slog.Info("LLM token usage", "input_tokens", input, "output_tokens", output, "context_tokens", cfg["context_length"], "input_tokens_estimated", estimated)
}
