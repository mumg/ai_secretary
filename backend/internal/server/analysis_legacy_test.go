package server

// Compatibility adapters keep pre-refactor regression fixtures readable. No
// production caller uses positional analysis arguments or request side fields.
func (q *request) llm(prompt string, input any, schema string, emit func(string), purpose ...string) (M, error) {
	return q.llmProgress(prompt, input, schema, emit, nil, purpose...)
}

func (q *request) llmProgress(prompt string, input any, schema string, emit, progress func(string), purpose ...string) (M, error) {
	call := AnalysisRequest{Prompt: prompt, Input: input, Schema: schema, Stream: AnalysisStream{Emit: emit, Progress: progress}}
	if len(purpose) > 0 {
		call.Purpose = AnalysisPurpose(purpose[0])
	}
	return q.analysisValue(call)
}

func (q *request) structuredAnalysis(id any, purpose, key, prompt, schema string, input M) (M, error) {
	return q.analysisValue(AnalysisRequest{Scope: &AnalysisScope{ID: id, Key: key}, Purpose: AnalysisPurpose(purpose), Prompt: prompt, Schema: schema, Input: input})
}

func (q *request) pairedAnalysis(id any, purpose, key, prompt, schema string, input []M) (M, error) {
	return q.analysisValue(AnalysisRequest{Scope: &AnalysisScope{ID: id, Key: key}, Purpose: AnalysisPurpose(purpose), Prompt: prompt, Schema: schema, Input: input})
}

func (q *request) analysisStep(id any, purpose, stage, key, prompt string, input any, schema string) (M, error) {
	answer, err := q.runAnalysisStep(AnalysisRequest{Scope: &AnalysisScope{ID: id, Key: key, Stage: stage}, Purpose: AnalysisPurpose(purpose), Prompt: prompt, Schema: schema, Input: input})
	return answer.Value, err
}
