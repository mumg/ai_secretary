package server

import (
	"errors"
	"strings"
	"time"
)

type analysisStreamCall func(string, any, string, func(string), string) (M, error)

// A streamed step saves only a draft while the provider is generating. After a
// deadline the next request includes the original input and the generated tail;
// the full joined answer is validated before the caller marks the step complete.
func resumeAnalysisStream(prompt string, input any, schema, purpose, draft string, save func(string) error, call analysisStreamCall) (M, error) {
	for attempt := 0; attempt < 3; attempt++ {
		prefix := draft
		requestPrompt, requestInput, requestSchema := prompt, input, schema
		if prefix != "" {
			requestPrompt += "\nПродолжи начатый ответ точно с места остановки. Выведи только недостающий текст, без повторения начала, вступления и Markdown."
			requestInput = M{"original_input": input, "generated_tail": boundedTail(prefix, 4000), "instruction": "Продолжи ответ после последнего символа generated_tail"}
			requestSchema = ""
		}
		lastSave := time.Now()
		segment := ""
		var saveErr error
		answer, err := call(requestPrompt, requestInput, requestSchema, func(current string) {
			segment = current
			draft = joinStreamContinuation(prefix, current)
			if time.Since(lastSave) >= 2*time.Second && saveErr == nil {
				saveErr = save(draft)
				lastSave = time.Now()
			}
		}, purpose)
		if saveErr != nil {
			return nil, saveErr
		}
		if err == nil {
			if prefix == "" {
				return answer, nil
			}
			draft = joinStreamContinuation(prefix, str(answer, "answer"))
			segmentAnswer := str(answer, "answer")
			answer, err = parseLLMContent(draft, schema)
			if err != nil && schema != "" {
				// Some models restart a complete JSON object despite the continuation
				// instruction. Accept it only after validating the original schema.
				if complete, completeErr := parseLLMContent(segmentAnswer, schema); completeErr == nil {
					answer, err, draft = complete, nil, segmentAnswer
				} else {
					// Appending another segment to completed malformed JSON cannot
					// repair its prefix. Clear it and retry the full original request.
					draft = ""
					if saveErr = save(draft); saveErr != nil {
						return nil, saveErr
					}
					if attempt < 2 {
						continue
					}
					return nil, err
				}
			}
			if err == nil {
				if saveErr = save(draft); saveErr != nil {
					return nil, saveErr
				}
				return answer, nil
			}
		}
		var failure *llmFailure
		if errors.As(err, &failure) && failure.terminal && !failure.tokenLimit {
			return nil, err
		}
		resumable := modelTimedOut(err) || errors.As(err, &failure) && failure.tokenLimit
		if segment == "" || (!resumable && prefix == "") {
			return nil, err
		}
		if saveErr = save(draft); saveErr != nil {
			return nil, saveErr
		}
		if attempt == 2 {
			return nil, err
		}
	}
	return nil, errors.New("stream continuation exhausted")
}

func boundedTail(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[len(runes)-limit:])
}

func joinStreamContinuation(prefix, suffix string) string {
	if prefix == "" || suffix == "" {
		return prefix + suffix
	}
	// Providers may repeat the tail despite the continuation instruction.
	maxOverlap := min(len([]rune(prefix)), len([]rune(suffix)), 400)
	left, right := []rune(prefix), []rune(suffix)
	for overlap := maxOverlap; overlap >= 8; overlap-- {
		if strings.EqualFold(string(left[len(left)-overlap:]), string(right[:overlap])) {
			return prefix + string(right[overlap:])
		}
	}
	return prefix + suffix
}
