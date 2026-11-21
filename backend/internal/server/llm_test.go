package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAnalysisPreservesDraftAndPublishesOnlySuccessfulOutput(t *testing.T) {
	for _, success := range []bool{false, true} {
		emitted, progress := "", ""
		cfg := M{"model": "sample", "api_key": "synthetic-secret", "context_length": 8192}
		result, err := executeAnalysis(context.Background(), AnalysisRequest{Stream: AnalysisStream{Emit: func(s string) { emitted += s }, Progress: func(s string) { progress = s }}}, cfg, func(call AnalysisRequest, _ M) (M, error) {
			call.Stream.Emit("draft")
			call.Stream.Progress("draft")
			if !success {
				return nil, &llmFailure{message: "truncated", tokenLimit: true}
			}
			return M{"answer": "complete"}, nil
		})
		if !success {
			if err == nil || emitted != "" || progress != "draft" {
				t.Fatal("draft lost or failed final output escaped", emitted, progress, err)
			}
			continue
		}
		if err != nil || emitted != "draft" || progress != "draft" || result.Model.ContextLength != 8192 {
			t.Fatal(result, emitted, progress, err)
		}
		encoded, _ := json.Marshal(result.Model)
		if strings.Contains(string(encoded), "synthetic-secret") || strings.Contains(string(encoded), "api_key") {
			t.Fatal("credential exposed")
		}
	}
}
func TestAnalysisCancellationDoesNotStartAnAttempt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := executeAnalysis(ctx, AnalysisRequest{}, M{}, func(AnalysisRequest, M) (M, error) { t.Fatal("cancelled request started"); return nil, nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestAssignedChatModelPublishesDraftBeforeAttemptFinishes(t *testing.T) {
	draft := ""
	_, err := executeAnalysis(context.Background(), AnalysisRequest{Stream: AnalysisStream{Progress: func(s string) { draft = s }, Live: true}}, M{}, func(call AnalysisRequest, _ M) (M, error) {
		call.Stream.Progress("Черновик")
		if draft != "Черновик" {
			t.Fatal("chat progress buffered")
		}
		return M{"answer": "Готово"}, nil
	})
	if err != nil || draft != "Черновик" {
		t.Fatal(draft, err)
	}
}

func TestLLMPublicTextHidesThinkingBoundaries(t *testing.T) {
	for _, sample := range []struct {
		text, answer string
		partial      bool
	}{
		{"да\n</think>\n\nда", "да", false},
		{"<think>Служебный текст</think>да", "да", false},
		{"<think>Незавершённое рассуждение", "", true},
		{"Начало </thi", "Начало ", true},
		{"Первый ", "Первый ", true},
		{"A <", "A <", false},
		{"да\nда", "да\nда", false},
	} {
		if got := llmPublicText(sample.text, sample.partial); got != sample.answer {
			t.Errorf("public text %q with partial=%t: got %q, want %q", sample.text, sample.partial, got, sample.answer)
		}
	}
}
