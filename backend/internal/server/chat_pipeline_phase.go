package server

// planning: no accepted plan (or new chat input requires one); execution: the
// cursor points to a step; assessment: every step is complete.
func chatPipelinePhase(agent M) string {
	if len(obj(agent, "replan_request")) > 0 {
		return "planning"
	}
	if state := obj(agent, "execution_plan"); len(state) > 0 {
		if chatExecutionPlanCurrent(state) != nil {
			return "execution"
		}
		return "assessment"
	}
	return "planning"
}

func chatPipelineSchemaPhase(schema string, input M) string {
	if schema == "ChatStepFinal" {
		return "assessment"
	}
	if phase := str(input, "pipeline_phase"); phase != "" {
		return phase
	}
	if len(obj(input, "execution_step")) > 0 {
		return "execution"
	}
	return "planning"
}

// input selects the scenario rules of this decision; nil keeps all of them.
func chatPipelinePrompt(phase string, input ...M) string {
	lead := "Определи, достигнута ли вся цель пользователя по имеющимся фактическим результатам. Если достигнута, верни action=answer с completion.status=achieved и объясни, какие результаты подтверждают все критерии; дополнительные действия не нужны. Если цель не достигнута, в этом же ответе верни action=plan с understanding и полным execution_plan достижения цели: порядок шагов, id, title и проверяемый expected_result каждого шага. Сохрани уже выполненное и планируй только недостающее. Не вызывай инструменты до принятия плана ядром. Если для оценки нужны инструкции навыка, используй prepare_skills и затем продолжи эту же оценку без отдельного перепланирования. Для обычного ответа без инструментов сформулируй ответ и отметь achieved, только если он полностью удовлетворяет просьбу."
	switch phase {
	case "execution":
		lead = "Выполни текущий шаг принятого execution_plan, указанный в execution_step, батчем вызовов инструментов (action=batch). Сохрани общую цель и порядок шагов. Опирайся на фактические результаты observations; ошибку вызова исправь следующим батчем. При необходимости дочитай данные или навыки в рамках этого шага; донасыщение не является новым планом."
	case "assessment":
		lead = "Все шаги execution_plan выполнены. Сопоставь фактические результаты с исходной целью, understanding и всеми критериями. При достижении цели верни action=answer, completion.status=achieved и итог по фактам. Если цель не достигнута, в этом же ответе верни action=plan с новым execution_plan и replan_reason для недостающего, сохранив готовые результаты и не повторяя выполненные изменения. Для подтверждённого препятствия верни answer с completion.status=blocked."
	}
	var selected M
	if len(input) > 0 {
		selected = input[0]
	}
	return lead + "\n" + chatPlannerRules(selected)
}
