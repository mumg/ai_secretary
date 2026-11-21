package server

import (
	"context"
	"strings"
)

// Transport may retry or recover a large document on the same selected model.
// Final output is emitted only after success. Progress remains available to
// interactive views and durable background checkpoints even on failure.
func executeAnalysis(ctx context.Context, call AnalysisRequest, cfg M, attempt func(AnalysisRequest, M) (M, error)) (AnalysisResponse, error) {
	if err := ctx.Err(); err != nil {
		return AnalysisResponse{}, err
	}
	var output []string
	emit := call.Stream.Emit
	if emit != nil {
		call.Stream.Emit = func(chunk string) { output = append(output, chunk) }
	}

	result, err := attempt(call, cfg)
	if err == nil && call.Schema == "" && strings.TrimSpace(str(result, "answer")) == "" &&
		(!call.nativeChatTools || len(workflowRecords(result["calls"])) == 0) {
		err = &llmFailure{message: "Модель вернула пустой ответ"}
	}
	if err != nil {
		return AnalysisResponse{}, err
	}

	if emit != nil {
		for _, chunk := range output {
			emit(chunk)
		}
	}
	return AnalysisResponse{Value: result, Model: analysisModel(cfg)}, nil
}
