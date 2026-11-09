package server

func chatPipelinePhase(agent M) string {
	if len(obj(agent, "replan_request")) > 0 {
		return "planning"
	}
	if len(obj(obj(agent, "program"), "error")) > 0 {
		return "correction"
	}
	if len(obj(agent, "execution_plan")) > 0 || len(obj(agent, "program")) > 0 {
		return "execution"
	}
	return "planning"
}

func chatPipelineSchemaPhase(schema string, input M) string {
	if schema == "ChatProgramFinal" {
		return "assessment"
	}
	if phase := str(input, "pipeline_phase"); phase != "" {
		return phase
	}
	if len(obj(input, "execution_plan")) > 0 || len(obj(input, "program_error")) > 0 {
		return "execution"
	}
	return "planning"
}

// input selects the scenario rules of this decision; nil keeps all of them.
func chatPipelinePrompt(phase string, input ...M) string {
	lead := "Определи, достигнута ли вся цель пользователя по имеющимся фактическим результатам. Если достигнута, верни action=answer с completion.status=achieved и объясни, какие результаты подтверждают все критерии; дополнительные действия не нужны. Если цель не достигнута, в этом же ответе верни action=plan с understanding и полным execution_plan достижения цели: порядок шагов, id, title и проверяемый expected_result каждого шага. Сохрани уже выполненное и планируй только недостающее. Не выбирай отдельное действие вместо плана и не генерируй скрипт до принятия плана ядром. Если для оценки нужны инструкции навыка, используй prepare_skills и затем продолжи эту же оценку без отдельного перепланирования. Для обычного ответа без инструментов сформулируй ответ и отметь achieved, только если он полностью удовлетворяет просьбу."
	switch phase {
	case "execution":
		lead = "Выполни текущий шаг принятого execution_plan, указанный в execution_step. Сохрани общую цель и порядок шагов. При необходимости дочитай данные или навыки в рамках этого шага; донасыщение не является новым планом."
	case "correction":
		lead = "Исправь текущий шаг или оставшийся план по program_error. Сохрани исходную цель, накопленные данные и выполненные действия. Чтение навыков — донасыщение коррекции, оно не заменяет и не сбрасывает план."
	}
	var selected M
	if len(input) > 0 {
		selected = input[0]
	}
	return lead + "\n" + chatPlannerRules(selected)
}
