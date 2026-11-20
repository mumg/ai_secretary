package server

// Review saved bytes against the current request, including reused drafts.
func (q *request) artifactPipelineTextContentProblem(original, state M) string {
	source := q.artifactLoad(original, obj(state, "document"))
	input := M{"goal_review": true, "user_request": original["query"], "text": source["content"]}
	q.artifactPipelineEvidence(original, state, input)
	input["skills"] = q.chatActiveSkills(state)
	input["resources"] = q.chatSkillResourceContext(state["skill_resource_refs"], q.chatActiveSkills(state))
	if baseline := obj(state, "baseline"); validUUID(str(baseline, "id")) {
		input["baseline"] = q.artifactLoad(original, baseline)
	}
	digest := hash(input)
	if state["text_content_checked_hash"] == digest {
		state["text_content_pending"] = false
		return ""
	}
	review, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatGoalReview", Reasoning: false,
		Prompt: "Проверь текст подготовленного файла как деловой пользователь по user_request. Сверь результат с фактами object_context/context_preparation и обязательной методикой skills/resources. Если просили анализ или заполненный документ, пустой шаблон, методические подсказки вместо содержания и игнорирование доступных источников означают faithful=false. Неизвестные реквизиты могут остаться null, но известные факты должны быть отражены. Если просят только показать или скачать прежний файл, не требуй нового анализа или переписывания его содержания. Сохраняй заданный смысл и факты. Памятка может пояснять перечисленные действия, но не должна сама назначать конкретные сроки, суммы, людей или обязательства, которых нет в поручении или baseline. Например, срок «до конца текущей рабочей недели» нельзя добавлять в памятку, если пользователь лишь попросил проверить сроки. Не считай правдоподобие подтверждением. Для явно запрошенного вымышленного примера допустимы обозначенные как пример допущения; не превращай их в реальные поручения. При правке baseline сохраняй незатронутое содержание. Не предъявляй требований к шрифту, геометрии или формату. faithful=false при неподтверждённых добавлениях или потере заданного смысла; issues содержит точную проблемную фразу и причину. permissions всегда пустой массив.", Input: input})
	if err != nil {
		return err.Error()
	}
	q.artifactEvent(original, "content.checked", M{"artifact": pick(obj(state, "document"), "id", "revision"), "verdict": review, "format": "text"})
	if review["faithful"] != true {
		return "Проверка текста выявила неподтверждённые добавления или потерю смысла: " + string(workflowJSON(review["issues"]))
	}
	state["text_content_checked_hash"], state["text_content_pending"] = digest, false
	return ""
}
