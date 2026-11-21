package server

import (
	"fmt"
	"strings"
)

func artifactPipelineRecordFailure(state, failure M) {
	previous := obj(state, "failure")
	if state["phase"] == "repair" && failure["kind"] == nil {
		failure["kind"] = previous["kind"]
		failure["tool_result"] = previous["tool_result"]
	}
	if str(failure, "kind") == "" {
		failure["kind"] = "execution"
	}
	failure["phase"], failure["cursor"], failure["step"] = state["phase"], state["cursor"], artifactPipelineCurrent(state)
	failure["source_ref"] = pick(obj(state, "document"), "id", "revision", "context_id", "context_revision")
	state["failure"] = failure
	history := append(workflowRecords(state["failures"]), failure)
	if len(history) > 9 {
		history = history[len(history)-9:]
	}
	state["failures"] = history
	state["repairs"] = num(state, "repairs") + 1
	state["phase"] = "plan"
	if artifactPipelineCurrent(state) != nil && (validUUID(str(obj(state, "document"), "context_id")) || str(artifactPipelineCurrent(state), "operation") == "show") {
		state["phase"] = "repair"
	}
	delete(state, "child")
	if semanticArtifact(state) {
		// Earlier reasoning is retained in events, but its failed decisions must
		// not become constraints on the next attempt.
		delete(state, "analyses")
		state["phase"] = "plan"
		if failure["kind"] != "llm_response" {
			state["inspection_review_pending"] = false
		}
		delete(state, "bound_step")
		delete(state, "fallback_steps")
		delete(state, "inspection_items")
	}
}

func artifactPipelineFailureSummaries(state M) []M {
	out := []M{}
	for _, failure := range workflowRecords(state["failures"]) {
		out = append(out, pick(failure, "kind", "message", "phase", "cursor", "source_ref"))
	}
	return out
}

func artifactPipelineQualityFailure(state M) bool {
	failure := obj(state, "failure")
	// Also resume checkpoints saved before failures had structured kinds.
	return failure["kind"] == "quality" || strings.HasPrefix(str(failure, "message"), "Результат не соответствует условиям качества инструмента:") || strings.HasPrefix(str(failure, "message"), "Проверка инструмента отклонила результат:")
}

// A changed working value invalidates downstream validation and assembled files.
// Retain their evidence, but inspect the new revision before assembly and show.
func artifactPipelineRepairRecheck(state M) {
	steps := workflowRecords(obj(state, "plan")["steps"])
	for i := min(int(num(state, "cursor")), len(steps)-1); i >= 0; i-- {
		if steps[i]["operation"] != "inspect" || steps[i]["input"] != "value" {
			continue
		}
		state["cursor"], state["phase"] = i, "execute"
		completedSteps := workflowRecords(state["completed"])
		for _, completed := range completedSteps {
			if num(completed, "position") >= float64(i) {
				completed["superseded"] = true
			}
		}
		state["completed"] = completedSteps
		return
	}
	state["phase"] = "plan"
}

// Some inspectors return a declared, already committed normalization of the
// working object. Publish it before interpreting the verdict or replanning.
func (q *request) artifactPipelineWorkingUpdate(original, state, result M) {
	doc, ref := obj(state, "document"), obj(result, "context_ref")
	if !validUUID(str(doc, "context_id")) || doc["context_id"] != ref["id"] || num(ref, "revision") <= num(doc, "context_revision") {
		return
	}
	working := q.chatContextRecord(str(ref, "id"), q.previewSession(original), false)
	file := q.saveToolFileMedia(M{}, M{"filename": str(obj(state, "plan"), "filename") + ".json", "destination": "temporary"}, workflowJSON(working["value"]), nil, true, "application/json")
	validation := M{"status": "normalized"}
	media := "application/json"
	if str(doc, "media_type") != "application/json" {
		validation["status"] = "needs_assembly"
	}
	state["document"] = q.artifactPublish(original, str(doc, "id"), int(num(doc, "revision")), str(doc, "title"), media, file, working, nil, validation, workflowRecords(state["skills"]))
	delete(state, "rendered")
	state["shown"] = false
}

func (q *request) artifactPipelineRepair(original, state M) string {
	doc := obj(state, "document")
	input := M{"user_request": original["query"], "failure": state["failure"], "failures": artifactPipelineFailureSummaries(state), "previous_attempts": state["repair_attempts"], "repair_strategy": state["repair_strategy"], "current_step": artifactPipelineCurrent(state), "document": doc, "rendered": state["rendered"], "skills": q.chatActiveSkills(state), "resources": q.chatSkillResourceContext(state["skill_resource_refs"], q.chatActiveSkills(state))}
	q.artifactPipelineEvidence(original, state, input)
	if validUUID(str(doc, "id")) {
		input["source"] = q.artifactLoad(original, doc)
	}
	baseline := obj(state, "baseline")
	if !validUUID(str(baseline, "id")) {
		baseline = obj(state, "repair_baseline")
	}
	if validUUID(str(baseline, "id")) {
		input["baseline"] = q.artifactLoad(original, baseline)
	}
	prompt := `Исправь незавершённый шаг по фактической диагностике. Технические размеры и компоновку решаешь ты: пользователь задаёт смысл и не должен давать инструкции по кеглю, высоте или расположению. Не создавай заново уже готовые части.
Если ошибка касается содержания, геометрии или оформления рабочего JSON-макета, верни action=patch и JSON Patch operations относительно source.value. Можно менять всю компоновку затронутой части и двигать соседние блоки, чтобы устранить пересечения; сохраняй смысл, все факты, ID, ресурсы и полные notes. Не добавляй команды выполнения в содержание. Размеры и положение исправляй по required_h, suggested_h и layout_constraints. Для уменьшенного кегля используй suggested_h из warnings/font_adjustments для requested_font_size, а не minimum_h для минимального шрифта. Восстанови requested_font_size (или from из automatic_adjustments) и установи высоту не меньше suggested_h с запасом; если после этого есть пересечения, перестрой соседние блоки или колонки в пределах холста. Сохрани размер, требуемый навыком.
Учитывай previous_attempts и failures. Уже отклонённая правка, пустая правка и повтор проверки неизменного невалидного макета не являются решением. Если точечные изменения не помогли, верни replan: планировщик загрузит сохранённый исходник и выберет другую компоновку, затем повторит инспекцию, сборку и показ. Не отменяй требования к качеству.
retry с пустыми operations допустим только после временного сбоя при пригодном входе, а не после отклонения качества. При неизвестном исходе не повторяй.
Если нужны другие инструменты или изменённый порядок шагов, верни replan. blocked допустим только для подтверждённого внешнего препятствия (нет доступа, недоступен ресурс), которое нельзя устранить внутри системы. Ошибка оформления не является таким препятствием.
reason — краткое объяснение выбранного исправления. operations имеют op/path/value; для remove value=null. Факты находятся в failure/source, не выдумывай выполненных действий.`
	decision, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatArtifactRepair", Prompt: prompt, Input: input, Reasoning: false})
	if err != nil {
		return err.Error()
	}
	q.artifactEvent(original, "plan.revised", M{"repair": decision, "retained_document": pick(doc, "id", "revision"), "retained_rendered": pick(obj(state, "rendered"), "id", "revision"), "cursor": state["cursor"]})
	attempts := append(workflowRecords(state["repair_attempts"]), M{"decision": decision, "source_ref": pick(doc, "id", "revision"), "cursor": state["cursor"]})
	if len(attempts) > 4 {
		attempts = attempts[len(attempts)-4:]
	}
	state["repair_attempts"] = attempts
	switch str(decision, "action") {
	case "replan":
		state["repair_strategy"] = "reflow"
		state["phase"] = "plan"
		return ""
	case "blocked":
		// A model's assertion alone cannot prove an external blocker. Technical
		// failures stay in recovery unless the executor observed denied access.
		if obj(state, "failure")["kind"] != "external" {
			state["repair_strategy"], state["phase"] = "reflow", "plan"
			return ""
		}
		state["repairs"] = 9
		return str(decision, "reason")
	case "retry":
		if artifactPipelineQualityFailure(state) {
			return "Повтор проверки без изменения невалидного макета запрещён: исправь причину или перепланируй компоновку"
		}
		state["phase"] = "execute"
		return ""
	case "patch":
		if !validUUID(str(doc, "context_id")) {
			return "Для адресной правки не найден рабочий JSON-макет"
		}
		working := q.chatContextRecord(str(doc, "context_id"), q.previewSession(original), true)
		if num(working, "revision") != num(doc, "context_revision") {
			return "Рабочий макет изменился до применения правки"
		}
		patched := chatContextPatchedValue(obj(working, "value"), decision["operations"])
		before, after := hash(obj(working, "value")), hash(patched)
		if before == after {
			return "Правка не изменяет макет: предложи исправление причины или другую компоновку"
		}
		for _, attempted := range stringsArray(state["repair_values"]) {
			if after == attempted && artifactPipelineQualityFailure(state) {
				state["repair_strategy"] = "reflow"
				return "Этот вариант макета уже проверялся: выбери другую компоновку вместо повторения правки"
			}
		}
		if len(workflowJSON(patched)) > 2<<20 {
			return "Исправленный макет превышает предел размера"
		}
		tool, problem := q.artifactPipelineFind(original, state, artifactPipelineCurrent(state))
		if problem != "" {
			return problem
		}
		if problem := workflowSchemaProblem(obj(tool, "input_schema"), patched); problem != "" {
			return "Правка нарушает контракт макета: " + problem
		}
		if len(obj(state, "repair_baseline")) == 0 {
			state["repair_baseline"] = pick(doc, "id", "revision")
		}
		q.exec("UPDATE chat_context_items SET value=$2,revision=revision+1,updated_at=now() WHERE id=$1", working["id"], workflowJSON(patched))
		working = q.chatContextRecord(str(working, "id"), q.previewSession(original), false)
		file := q.saveToolFileMedia(M{}, M{"filename": str(obj(state, "plan"), "filename") + ".json", "destination": "temporary"}, workflowJSON(patched), nil, true, "application/json")
		state["document"] = q.artifactPublish(original, str(doc, "id"), int(num(doc, "revision")), str(doc, "title"), "application/json", file, working, nil, M{"status": "repaired", "reason": decision["reason"]}, workflowRecords(state["skills"]))
		delete(state, "rendered")
		state["shown"] = false
		state["repair_values"] = append(stringsArray(state["repair_values"]), before, after)
		artifactPipelineRepairRecheck(state)
		return ""
	default:
		return fmt.Sprintf("Неподдерживаемое действие исправления: %s", str(decision, "action"))
	}
}
