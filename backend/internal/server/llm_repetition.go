package server

import (
	"regexp"
	"strings"
)

// Stop only long, exact, consecutive repeats. Normal lists and recurring JSON
// keys are not loops; whitespace and short boilerplate are insufficient.
func repeatingLLMOutput(text string) bool {
	if repeatingResourceBindings(text) {
		return true
	}
	// A started answer that only adds whitespace (a grammar-constrained model
	// stuck between JSON tokens) never ends on its own; stop it like a loop.
	if trimmed := strings.TrimRight(text, " \t\r\n"); trimmed != "" && len(text)-len(trimmed) >= 4096 {
		return true
	}
	const repeats, minPeriod, anchorSize = 8, 512, 128
	// Bound diagnostic work, not the generated answer. Find candidate periods
	// from matching suffixes instead of trying every length up to a 4 KiB cap.
	const window = 512 << 10
	if len(text) > window {
		text = text[len(text)-window:]
	}
	if len(text) < repeats*minPeriod || len(strings.TrimSpace(text[len(text)-512:])) < 32 {
		return false
	}
	end := len(text)
	anchor := text[end-anchorSize:]
	base := end - end/repeats - anchorSize
	search := text[base : end-minPeriod]
	for {
		match := strings.LastIndex(search, anchor)
		if match < 0 {
			break
		}
		width := end - anchorSize - base - match
		tail := text[end-width:]
		repeated := true
		for n := 2; n <= repeats; n++ {
			if text[end-n*width:end-(n-1)*width] != tail {
				repeated = false
				break
			}
		}
		if repeated {
			return true
		}
		// Search earlier occurrences only; this also widens the candidate period.
		search = search[:match+anchorSize-1]
	}
	return false
}

// Renaming aliases does not make a repeated resource catalog useful.
// Match declarations only: recurring UUIDs in actual document data are valid.
var llmResourceBinding = regexp.MustCompile(`(?:const|let|var)\s+[A-Za-z_$][A-Za-z0-9_$]*\s*=\s*\\?["']([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})`)

func repeatingResourceBindings(text string) bool {
	if len(text) < 4096 {
		return false
	}
	if len(text) > 65536 {
		text = text[len(text)-65536:]
	}
	matches := llmResourceBinding.FindAllStringSubmatch(text, -1)
	for width := 16; width <= min(256, len(matches)/4); width++ {
		distinct := map[string]bool{}
		repeated := true
		for i := 0; i < width; i++ {
			id := strings.ToLower(matches[len(matches)-1-i][1])
			distinct[id] = true
			for cycle := 1; cycle < 4; cycle++ {
				if strings.ToLower(matches[len(matches)-1-i-cycle*width][1]) != id {
					repeated = false
					break
				}
			}
			if !repeated {
				break
			}
		}
		if repeated && len(distinct) >= 12 {
			return true
		}
	}
	return false
}

func llmRepetitionFailure(schema, content string) *llmFailure {
	failure := &llmFailure{message: "Генерация остановлена: модель зациклилась на повторении текста", terminal: true, repetition: true}
	if chatStepResponseSchema(schema) {
		failure.message += ". Не повторяй каталоги идентификаторов: передавай инструменту только нужные file_id."
		failure.invalidDecision = M{"unparsed_response": content, "generation_error": "repetition"}
	}
	return failure
}

func llmDecisionRecoverySchema(name string) bool {
	return chatStepResponseSchema(name) || name == "ChatGoalReview" || name == "ChatBatchAchievementReview" || name == "ChatCompletionReview" || name == "ChatSkillSelection" || name == "ChatSemanticArtifactStep" || name == "ArtifactContentReview" || name == "ChatArtifactPlan"
}

func llmTruncatedDecisionFailure(schema, content string) *llmFailure {
	failure := &llmFailure{message: "Ответ модели обрезан по лимиту токенов", tokenLimit: true}
	if chatStepResponseSchema(schema) {
		failure.terminal = true
		failure.invalidDecision = M{"unparsed_response": content, "generation_error": "output_limit"}
	}
	return failure
}
