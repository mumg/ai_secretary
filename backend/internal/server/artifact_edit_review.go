package server

func (q *request) artifactReviewEditConsequences(original, state, step M) string {
	doc, base := obj(state, "document"), obj(state, "repair_baseline")
	if !validUUID(str(base, "id")) {
		return ""
	}
	before := obj(q.artifactSemanticLoad(original, base), "value")
	after := obj(q.artifactSemanticLoad(original, doc), "value")
	delta := artifactContentDelta(before, after)
	if len(delta) == 0 {
		delete(obj(state, "content_corrections"), "visible_issues")
		artifactSemanticPruneContentCorrections(state, after)
		return ""
	}
	input := M{"user_request": original["query"], "current_step": pick(step, "kind", "goal"), "changes": delta}
	review, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatGoalReview", Reasoning: false,
		Prompt: "Проверь только фактическую смысловую разницу правки по changes (слайды сопоставлены по slide_id). before — исходное содержание до технических исправлений, after — текущая версия. Исправление размеров не разрешает заменять тему, пункты, числа или заметки другим содержимым. Сокращение видимого текста допустимо с сохранением всех смысловых пунктов и полных notes. Явно запрошенные пользователем изменения смысла допустимы; добавление пропущенного исходного содержания тоже. Не проверяй геометрию, стиль и ранее отсутствующие данные, которых эта правка не касалась. faithful=false при незапрошенных потерях или подмене. issues перечисляет slide_id, что потеряно и что восстановить; permissions=[].", Input: input})
	if err != nil {
		state["step_failure_kind"] = "llm_response"
		return err.Error()
	}
	q.artifactEvent(original, "content.edit_reviewed", M{"artifact": pick(doc, "id", "revision"), "baseline": base, "changes": delta, "verdict": review})
	if review["faithful"] != true {
		state["semantic_edit_pending"] = true
		state["content_corrections"] = M{"visible_issues": review["issues"]}
		return "Правка изменила смысл сохранённого документа; восстанови указанные части по repair_source: " + string(workflowJSON(review["issues"]))
	}
	delete(obj(state, "content_corrections"), "visible_issues")
	artifactSemanticPruneContentCorrections(state, after)
	return ""
}
