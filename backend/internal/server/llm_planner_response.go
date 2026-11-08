package server

func chatPlannerSchema(schema string) bool {
	return schema == "ChatToolStart" || schema == "ChatToolDecision" || schema == "ChatProgramPlan" || schema == "ChatProgramFinal"
}

func unexpectedPlannerToolCall() error {
	return &llmFailure{message: "Модель вернула нативный вызов инструмента вместо JSON по схеме", unexpectedToolCall: true, terminal: true}
}

func hasNativeToolCalls(message M) bool {
	switch calls := message["tool_calls"].(type) {
	case []any:
		return len(calls) > 0
	case []M:
		return len(calls) > 0
	}
	return false
}
