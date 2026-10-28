package server

import (
	"context"
	"errors"
	"strings"
)

// Persistence and transport are adapters; cascade policy is testable without
// a database, HTTP server, model configuration files or provider process.
type analysisCascade struct {
	Steps    []M
	Start    int
	Explicit bool
	Attempt  func(AnalysisRequest, M, bool) (M, error)
	Wait     func(M)
	Clear    func()
}

func executeAnalysisCascade(ctx context.Context, call AnalysisRequest, ports analysisCascade) (AnalysisResponse, error) {
	schema := call.Schema
	emit, progress := call.Stream.Emit, call.Stream.Progress
	var last error
	for _, cfg := range ports.Steps {
		if int(num(cfg, "cascade_step")) < ports.Start {
			continue
		}
		if err := ctx.Err(); err != nil {
			return AnalysisResponse{}, err
		}
		if message := str(cfg, "connection_error"); message != "" {
			ports.Wait(cfg)
			return AnalysisResponse{}, &llmFailure{message: message, unavailable: true}
		}
		var output []string
		var buffered func(string)
		if emit != nil {
			buffered = func(chunk string) { output = append(output, chunk) }
		}
		stepProgress := progress
		completeProgress := ""
		liveChat := call.Stream.Live
		if ports.Explicit && progress != nil && !liveChat {
			stepProgress = func(value string) { completeProgress = value }
		}
		attemptCall := call
		attemptCall.Stream = AnalysisStream{Emit: buffered, Progress: stepProgress}
		result, err := ports.Attempt(attemptCall, cfg, ports.Explicit)
		if err == nil && schema == "" && strings.TrimSpace(str(result, "answer")) == "" {
			err = &llmFailure{message: "Модель вернула пустой ответ"}
		}
		if err == nil {
			ports.Clear()
			if ports.Explicit && progress != nil && !liveChat {
				progress(completeProgress)
			}
			if emit != nil {
				for _, chunk := range output {
					emit(chunk)
				}
			}
			return AnalysisResponse{Value: result, Model: analysisModel(cfg)}, nil
		}
		last = err
		if ctx.Err() != nil {
			ports.Wait(cfg)
			return AnalysisResponse{}, err
		}
		if ports.Explicit && progress != nil {
			progress("")
		}
		if errors.Is(err, errLLMRoutingChanged) {
			return AnalysisResponse{}, err
		}
		var failure *llmFailure
		if !errors.As(err, &failure) || failure.unavailable {
			ports.Wait(cfg)
			return AnalysisResponse{}, err
		}
	}
	ports.Clear()
	if last == nil {
		last = &llmFailure{message: "Подключение модели недоступно", unavailable: true}
	}
	return AnalysisResponse{}, last
}
