package server

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAnalysisCascadeKeepsUnavailableModelAndResumesThere(t *testing.T) {
	steps := []M{{"model": "first", "cascade_step": 1}, {"model": "second", "cascade_step": 2}, {"model": "third", "cascade_step": 3}}
	called, waiting := []int{}, 0
	ports := analysisCascade{Steps: steps, Start: 1, Explicit: true,
		Wait: func(cfg M) { waiting = int(num(cfg, "cascade_step")) }, Clear: func() { waiting = 0 },
		Attempt: func(call AnalysisRequest, cfg M, explicit bool) (M, error) {
			step := int(num(cfg, "cascade_step"))
			called = append(called, step)
			if step == 1 {
				return nil, &llmFailure{message: "invalid response"}
			}
			return nil, &llmFailure{message: "temporarily unavailable", unavailable: true}
		}}
	_, err := executeAnalysisCascade(context.Background(), AnalysisRequest{Purpose: "message_analysis"}, ports)
	if err == nil || waiting != 2 || !reflect.DeepEqual(called, []int{1, 2}) {
		t.Fatalf("unexpected cascade: called=%v wait=%d error=%v", called, waiting, err)
	}
	ports.Start, called = waiting, nil
	ports.Attempt = func(call AnalysisRequest, cfg M, explicit bool) (M, error) {
		called = append(called, int(num(cfg, "cascade_step")))
		return M{"answer": "complete"}, nil
	}
	result, err := executeAnalysisCascade(context.Background(), AnalysisRequest{}, ports)
	if err != nil || waiting != 0 || result.Model.Name != "second" || !reflect.DeepEqual(called, []int{2}) {
		t.Fatalf("resume changed model: %+v called=%v wait=%d error=%v", result, called, waiting, err)
	}
}

func TestAnalysisCascadePublishesOnlySuccessfulOutputAndSafeModelMetadata(t *testing.T) {
	var emitted, progress string
	call := AnalysisRequest{Stream: AnalysisStream{Emit: func(s string) { emitted += s }, Progress: func(s string) { progress = s }}}
	result, err := executeAnalysisCascade(context.Background(), call, analysisCascade{
		Steps: []M{{"cascade_step": 1}, {"cascade_step": 2, "model": "sample", "api_key": "synthetic-secret", "context_length": 8192}}, Start: 1, Explicit: true,
		Wait: func(M) {}, Clear: func() {},
		Attempt: func(call AnalysisRequest, cfg M, explicit bool) (M, error) {
			if num(cfg, "cascade_step") == 1 {
				call.Stream.Emit("discard")
				call.Stream.Progress("discard")
				return nil, &llmFailure{message: "truncated", tokenLimit: true}
			}
			call.Stream.Emit("complete")
			call.Stream.Progress("complete")
			return M{"answer": "complete"}, nil
		}})
	if err != nil || emitted != "complete" || progress != "complete" || result.Model.ContextLength != 8192 {
		t.Fatalf("failed output escaped: emitted=%q progress=%q model=%+v error=%v", emitted, progress, result.Model, err)
	}
	encoded, _ := json.Marshal(result.Model)
	if strings.Contains(string(encoded), "synthetic-secret") || strings.Contains(string(encoded), "api_key") {
		t.Fatal("model metadata contains credentials")
	}
}

func TestAnalysisCascadeCancellationDoesNotStartAnAttempt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := executeAnalysisCascade(ctx, AnalysisRequest{}, analysisCascade{Steps: []M{{"cascade_step": 1}}, Start: 1, Attempt: func(AnalysisRequest, M, bool) (M, error) { t.Fatal("cancelled request started"); return nil, nil }})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestExplicitChatCascadePublishesDraftBeforeAttemptFinishes(t *testing.T) {
	var draft string
	_, err := executeAnalysisCascade(context.Background(), AnalysisRequest{
		Purpose: "chat_conversation", Stream: AnalysisStream{Progress: func(value string) { draft = value }, Live: true},
	}, analysisCascade{Steps: []M{{"cascade_step": 1}}, Start: 1, Explicit: true, Clear: func() {},
		Attempt: func(call AnalysisRequest, _ M, _ bool) (M, error) {
			call.Stream.Progress("Черновик")
			if draft != "Черновик" {
				t.Fatal("chat progress stayed buffered")
			}
			return M{"answer": "Готовый ответ"}, nil
		}})
	if err != nil || draft != "Черновик" {
		t.Fatalf("chat progress %q: %v", draft, err)
	}
}
