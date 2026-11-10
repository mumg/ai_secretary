package server

// planning: no accepted plan (or new chat input requires one); execution: the
// cursor points to a step; assessment: a batch is verified or legacy steps are complete.
func chatPipelinePhase(agent M) string {
	if len(obj(agent, "replan_request")) > 0 {
		return "planning"
	}
	if boolean(agent, "batch_assessment_ready") {
		return "assessment"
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
	lead := "Определи, достигнута ли вся цель пользователя по имеющимся фактическим результатам. Если достигнута, верни action=answer с completion.status=achieved и объясни, какие результаты подтверждают все критерии; дополнительные действия не нужны. Если цель не достигнута, в этом же ответе верни action=plan с understanding и execution_plan известных этапов достижения цели: порядок шагов, id, title и проверяемый expected_result каждого шага. Неизвестные промежуточные этапы не выдумывай: батч может закончиться заданием plan_next_batch по новым данным. Сохрани уже выполненное и планируй только недостающее. Подготовку и выдачу итогового ответа в чате не выделяй отдельным предметным шагом: это этап assessment. До принятия плана запрещены предметные действия action=batch; ядерное чтение методик через prepare_skills и данных через prepare_context разрешено и не требует плана. Подходящий навык обязателен до плана и ответа. Если доступна подходящая методика и её текущие инструкции ещё не прочитаны, обязательно используй prepare_skills и затем продолжи эту же оценку без отдельного перепланирования. Для обычного ответа без инструментов сформулируй ответ и отметь achieved, только если он полностью удовлетворяет просьбу."
	switch phase {
	case "execution":
		lead = "Выполни текущий шаг принятого execution_plan, указанный в execution_step, батчем вызовов инструментов (action=batch) с запланированным последним этапом finish=verify или finish=plan_next_batch. Сохрани общую цель и порядок шагов. Опирайся на фактические результаты observations; ошибку вызова исправь следующим батчем. При необходимости дочитай данные; инструкции подходящей методики и её обязательные ресурсы должны быть прочитаны до действий; донасыщение не является новым планом."
	case "assessment":
		lead = "Все шаги execution_plan выполнены. Сопоставь фактические результаты с исходной целью, understanding и всеми критериями. При достижении цели верни action=answer, completion.status=achieved и итог по фактам. Если цель не достигнута, в этом же ответе верни action=plan с новым execution_plan и replan_reason для недостающего, сохранив готовые результаты и не повторяя выполненные изменения. Для подтверждённого препятствия верни answer с completion.status=blocked."
	}
	var selected M
	if len(input) > 0 {
		selected = input[0]
	}
	if phase == "assessment" && boolean(selected, "batch_assessment_ready") {
		lead = "Запланированная проверка батча подтвердила перечисленные достижения (verified_batch_checkpoint). Оцени всю цель по исходным completion_criteria и фактическим результатам. Если цель достигнута, верни answer с achieved: подготовка и выдача итогового ответа выполняются на этом этапе, отдельный служебный шаг «сообщить ответ» не должен блокировать итог. Не считай остальные шаги автоматически выполненными. Если чего-то ещё не хватает, верни plan с replan_reason и только недостающими действиями, сохраняя полученные результаты. Для подтверждённого препятствия допустим blocked."
	}
	if phase == "execution" {
		if boolean(selected, "batch_verification_due") {
			lead += "\nПосле трёх батчей продолжения обязательна проверка текущего шага. Верни action=batch с finish=verify; expected_result принятого execution_step ядро включит в список проверок. Для уже полученного результата допустим calls:[]. Итоговый answer, включая blocked, не заменяет эту проверку, даже если batch_continuation.instruction просит сформировать ответ. Если результат неполон, добавь нужные исправляющие вызовы перед проверкой. Отрицательная проверка оставит шаг текущим и разрешит дальнейшее планирование; не выдавай её за завершение."
		}
		if next := obj(selected, "batch_continuation"); len(next) > 0 {
			lead += "\nПоследний этап предыдущего батча — задание спланировать следующий батч. Выполни batch_continuation.instruction по уже полученным результатам. Верни конкретный батч с нужными вызовами либо calls:[] и finish=verify для уже полученных результатов, а не пересылай то же задание самому себе. Слова «верифицировано» в instruction не заменяют отдельную проверку finish=verify. Не повторяй завершённые вызовы и не придумывай неизвестные промежуточные этапы; если нужна новая информация, запланируй её получение и затем plan_next_batch."
			if len(stringsArray(next["errors"])) > 0 {
				lead += "\nПредыдущий батч содержит ошибки в batch_continuation.errors. Сначала исправь фактические отказы observations. Название инструмента и обещание в instruction не доказывают, что именно этот инструмент был вызван; используй реальные tool_id, status и arguments результатов."
			}
		}
	}
	return lead + "\n" + chatPlannerRules(selected)
}
