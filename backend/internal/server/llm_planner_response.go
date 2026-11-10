package server

func chatPlannerSchema(schema string) bool {
	return schema == "ChatToolStart" || schema == "ChatToolDecision" || schema == "ChatStepPlan" || schema == "ChatStepFinal"
}

const llmReasoningOnlyRecoveryPrompt = "Предыдущая попытка израсходовала весь доступный вывод на рассуждение и не вернула ответ. Не повторяй рассуждение: сразу верни ответ в требуемом формате. Если работа шага велика, выполни её меньшей частью и передай остаток следующему батчу."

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
