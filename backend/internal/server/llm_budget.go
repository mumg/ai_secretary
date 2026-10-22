package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"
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
	encoded, _ := json.Marshal(messages)
	size := len(encoded) + len(schema)
	pieces := genericTokenCount(string(encoded)) + genericTokenCount(string(schema))
	return (pieces*5+3)/4 + 512, size
}

type llmModelLimit struct {
	tokens  int
	expires time.Time
}

func llmBudgetKey(cfg M) string {
	return hash([]string{str(cfg, "provider"), str(cfg, "base_url"), str(cfg, "model"), str(cfg, "api_key")})
}

// Discover only Ollama's native limit. A context size configured for a remote
// OpenAI-compatible server is a hard ceiling: a client cannot resize its model.
func (s *Server) ollamaContextLimit(ctx context.Context, cfg M) int {
	key := llmBudgetKey(cfg)
	if value, ok := s.llmModelLimits.Load(key); ok {
		cached := value.(llmModelLimit)
		if time.Now().Before(cached.expires) {
			return cached.tokens
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, _ := json.Marshal(M{"model": cfg["model"]})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(str(cfg, "base_url"), "/")+"/api/show", bytes.NewReader(body))
	limit := 0
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		if key := str(cfg, "api_key"); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		response, e := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if e == nil {
			defer response.Body.Close()
			if response.StatusCode == http.StatusOK {
				var value M
				if json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&value) == nil {
					info := obj(value, "model_info")
					architecture := str(info, "general.architecture")
					n := num(info, architecture+".context_length")
					if architecture != "" && n >= 4096 && n <= 1<<30 {
						limit = int(n)
					}
				}
			}
		}
	}
	ttl := 5 * time.Minute
	if limit == 0 {
		ttl = 30 * time.Second
	}
	s.llmModelLimits.Store(key, llmModelLimit{limit, time.Now().Add(ttl)})
	return limit
}

func chooseLLMContext(input, output, current, ceiling int) (int, error) {
	required := input + output
	if required > ceiling {
		return 0, &llmFailure{terminal: true, contextLimit: true, message: fmt.Sprintf("Недостаточно контекста модели: оценка входа с запасом — %d токенов, резерв ответа — %d, доступно — %d. Увеличьте предел контекста или обработайте материал частями.", input, output, ceiling)}
	}
	chosen := min(current, ceiling)
	for chosen < required {
		chosen = min(ceiling, max(4096, chosen*2))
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
	current := int(num(cfg, "context_length"))
	if current <= 0 {
		current = 16384
	}
	// An estimate is not an authoritative tokenizer for a remote model. Never
	// reject its request or derive a tiny generation cap from that estimate.
	if openAICompatible(str(cfg, "provider")) && str(cfg, "provider") != "llama_cpp" {
		effective := copyMap(cfg)
		effective["context_length"] = current
		effective["effective_output_tokens"] = 0
		slog.Info("LLM token budget", "input_tokens_estimated", input, "context_tokens", current, "generation_limit", "provider_default", "count_method", "generic_tokenizer_with_margin")
		return effective, nil
	}
	maximumMode := str(cfg, "context_mode") == "maximum"
	reserve := output
	if reserve <= 0 {
		reserve = 1
	}
	ceiling := current
	provider := str(cfg, "provider")
	if provider == "llama_cpp" && (maximumMode || input+reserve > current) {
		ceiling = 131072
	}
	if provider == "ollama" && (maximumMode || input+reserve > current) {
		maximum := int(num(cfg, "max_context_length"))
		if maximum == 0 {
			maximum = 131072
		}
		ceiling = min(maximum, 131072)
		if input+reserve > ceiling {
			_, err := chooseLLMContext(input, reserve, current, ceiling)
			return nil, err
		}
		native := q.server.ollamaContextLimit(ctx, cfg)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if native == 0 {
			if input+reserve > current {
				return nil, &llmFailure{unavailable: true, message: "Не удалось определить предел контекста модели. Проверьте доступность Ollama или задайте достаточный контекст вручную."}
			}
			// Older gateways may not expose metadata: their configured window remains the ceiling.
			ceiling = current
		} else {
			ceiling = min(ceiling, native)
		}
	}
	if maximum := int(num(cfg, "max_context_length")); maximum > 0 && (provider == "ollama" || provider == "llama_cpp") {
		ceiling = min(ceiling, maximum)
	}
	if maximumMode {
		current = ceiling
	}
	chosen, err := chooseLLMContext(input, reserve, current, ceiling)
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

func (s *Server) observeLLMTokens(cfg M, messages []M, schema json.RawMessage, result M) {
	input, output := int(num(result, "prompt_eval_count")), int(num(result, "eval_count"))
	if usage := obj(result, "usage"); usage != nil {
		input, output = int(num(usage, "prompt_tokens")), int(num(usage, "completion_tokens"))
	}
	if input <= 0 {
		return
	}
	_, size := llmInputEstimate(messages, schema)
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
	slog.Info("LLM token usage", "input_tokens", input, "output_tokens", output, "context_tokens", cfg["context_length"])
}
