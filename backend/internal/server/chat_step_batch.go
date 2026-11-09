package server

import (
	"fmt"
	"strings"
)

// Every step of the accepted execution_plan is executed by the model itself:
// each decision is one batch of up to eight independent tool calls for the
// current step. The core runs the batch, returns the factual results to the
// next decision and moves the cursor only after a batch that the model marked
// step_complete has finished without errors.
const (
	chatBatchCallLimit         = 8
	chatBatchMaxArgumentBytes  = 8 << 20
	chatAssessmentReplanLimit  = 3
	chatStepResultLimitInRunes = 8000
)

const chatStepPrompt = `Исполнение: если execution_plan ещё не принят и цель не достигнута, верни action=plan с understanding и полным execution_plan:[{id:"research",title:"Изучить данные",expected_result:"Достаточные факты и ссылки"},{id:"deliver",title:"Создать результат",expected_result:"Результат сохранён и показан"}]. Каждый шаг имеет проверяемый expected_result; порядок и курсор хранит ядро. Чтение навыков и справочников не включай отдельными шагами: это action=prepare_skills перед предметным шагом. understanding — общая цель и полные критерии поручения, она не сужается до текущего шага.
При принятом execution_plan выполняй только execution_step: action=batch, execution_step_id=его id, calls — до 8 независимых вызовов инструментов [{tool_id,arguments,require_review?}] с точными tool_id из tools и arguments по input_schema. Зависимые вызовы выполняй в следующем батче, когда результаты предыдущего появятся в observations. Не повторяй уже выполненные вызовы с теми же аргументами и не создавай заново готовые результаты.
step_complete=true означает: после успешного выполнения всех вызовов этого батча expected_result текущего шага достигнут, ядро перейдёт к следующему шагу. step_result — факты, выводы и ссылки шага для следующих шагов и итоговой оценки; пиши его только по фактическим результатам observations. Если для expected_result нужны результаты вызовов этого батча, укажи step_complete=false и заверши шаг следующим батчем. Шаг анализа без инструментов — calls:[] со step_complete=true и step_result. Батч с ошибкой вызова не завершает шаг: execution_step_problem сообщает причину, ошибку вызова разбери в observations и исправь вызов, а не повторяй его без изменений.
Не выдумывай ID, адреса, ссылки и результаты: используй только значения из observations, working_context, step_artifacts и контекста поручения. Если инструмента нет в tools, найди его через core.tools.search в батче и вызови в следующем батче. Если данные или методика опровергли предпосылки плана, верни action=plan с исправленным оставшимся execution_plan и конкретным replan_reason; сохрани завершённый префикс неизменным или опусти его, исправление завершённого результата получает новый ID. Сам запрос дополнительных данных или навыка не является перепланированием.
Донасыщение: action=prepare_skills вызывает известные ядерные функции чтения навыков и их файлов; action=prepare_context читает память и рабочий контекст прямыми инструментами чтения. Оба действия сохраняют план и текущий шаг.
Если текущий шаг невозможно выполнить из-за подтверждённого препятствия (нет доступа, нет данных у пользователя, отказ), верни action=answer с completion.status=blocked и конкретной причиной. После последнего шага ядро запрашивает оценку достижения общей цели: answer с achieved по фактам либо новый execution_plan с replan_reason для недостающего.
Изменяющий инструмент выполняется, только если требуемый им флаг (requires_permission) установлен в контексте чата проверкой понимания поручения по явной просьбе пользователя; иначе вызов отклоняется с названием инструмента и флага. Внутренние действия (рабочая память, предпросмотр, временные файлы) флага не требуют. Для согласования конкретных параметров используй require_review или core.review.
decision_error означает отказ схемы или проверки решения до исполнения: разбери previous_response вместе с message и исправь указанное нарушение в текущем шаге.
Запись core.chat_context.save хранит исходные данные, но не создаёт пользовательский файл и не показывает предпросмотр. Для показа используй инструмент с preview_format из фактического каталога; чтение документа возвращает данные, но не показывает страницы. Инструментам с context_id/context_revision передавай ссылку на сохранённую запись рабочего контекста вместо повторения всего содержимого. files содержит метаданные реально загруженных или созданных файлов; их id подходит для file_id. ID записи памяти нельзя передавать как file_id или использовать для download_url; ссылку бери только из результата инструмента. Шаг показа не может состоять из ответа без вызова инструмента показа.
input.artifacts — словарь ссылок на результаты завершённых шагов по execution_step_id (step_artifacts): id, revision, path и structure сохранённой записи. Для точных данных прочитай запись через core.chat_context.read с этими id, revision и path; не придумывай ключи и не обращайся к записям по чужим UUID.
При продолжении continuation содержит выбранное прежнее поручение: исходную цель, прежний execution_plan с прогрессом и последний отказ. Используй уже восстановленные active_skills и ссылки artifacts. Исходный текст сообщения читается через continuation.source.reader. Предыдущий план является контекстом: при просьбе продолжить планируй только оставшуюся работу, без автоматического повтора прежних изменений.
skill_resources содержит прочитанные ресурсы {file_id,skill_id,status,result:{path,text,next_offset,...}}. Применяй их инструкции; file_id ресурса передавай инструментам плагинов напрямую. Не создавай отдельный шаг проверки их загрузки.`

func chatStepEffects(tool, args M) bool {
	return chatToolHasSideEffects(tool, args) || strings.HasPrefix(str(tool, "id"), "mcp.") || strings.HasPrefix(str(tool, "id"), "mcp:")
}

// chatStepBatchAccept starts the calls of one batch for the current step.
// A returned problem means the decision was rejected before any call started.
func (q *request) chatStepBatchAccept(decision, env, step, run, agent, current M, catalog []M, live *chatLiveWriter, key string) string {
	original := obj(env, "original")
	state := obj(agent, "execution_plan")
	if len(state) == 0 {
		return "Сначала сформируй и прими полный execution_plan через action=plan"
	}
	if problem := chatExecutionPlanStepProblem(decision, state); problem != "" {
		return problem
	}
	calls := workflowRecords(decision["calls"])
	complete := boolean(decision, "step_complete")
	if len(calls) > chatBatchCallLimit {
		return fmt.Sprintf("Батч содержит не более %d независимых вызовов; зависимые вызовы выполняй следующим батчем", chatBatchCallLimit)
	}
	if len(calls) == 0 && !complete {
		return "Пустой батч без завершения шага не продвигает работу: добавь вызовы инструментов или заверши шаг с step_result"
	}
	if complete && len(calls) == 0 && strings.TrimSpace(str(decision, "step_result")) == "" {
		return "Шаг без вызовов инструментов завершается только с step_result по фактическим данным"
	}
	if len([]rune(str(decision, "step_result"))) > chatStepResultLimitInRunes {
		return fmt.Sprintf("step_result ограничен %d символами; большие данные сохраняй в рабочем контексте", chatStepResultLimitInRunes)
	}
	effect := false
	for _, call := range calls {
		id := str(call, "tool_id")
		if chatSkillPreparationTool(id) {
			return "Навыки и их ресурсы читаются через action=prepare_skills, а не в батче: " + id
		}
		if tool := chatCatalogTool(catalog, id); tool != nil && chatStepEffects(tool, obj(call, "arguments")) && id != "core.review" {
			effect = true
		}
	}
	if !q.chatStepReviewGoal(agent, original, current, effect) {
		return "" // The rejected interpretation requested a new plan.
	}
	observations := workflowRecords(agent["observations"])
	seen := append([]M{}, observations...)
	children, runs, invalid := []M{}, []string{}, 0
	for i, call := range calls {
		live.publish(chatUpdate{Stage: "tool_preparation", Message: q.contactText("Готовлю вызов: ", "Preparing call: ", "正在准备调用：") + q.chatCallProgress(call, catalog, observations)})
		actual := pick(call, "tool_id", "arguments", "require_review")
		if tool := chatCatalogTool(catalog, str(call, "tool_id")); strings.HasPrefix(str(tool, "id"), "mcp:") || strings.HasPrefix(str(tool, "id"), "mcp.") {
			actual["require_review"] = true
		}
		frame, problem := q.chatStartTool(actual, env, step, run, seen, key+fmt.Sprint(":", i), current, true)
		if problem != "" {
			invalid++
			agent["last_problem"] = problem
			observations = append(observations, M{"tool_id": call["tool_id"], "arguments": call["arguments"], "status": "invalid_call", "error": problem, "execution_step_id": decision["execution_step_id"]})
			continue
		}
		frame["execution_step_id"] = decision["execution_step_id"]
		children = append(children, frame)
		runs = append(runs, str(frame, "id"))
		seen = append(seen, M{"tool_id": call["tool_id"], "arguments": call["arguments"], "status": "STARTED"})
	}
	agent["observations"] = observations
	agent["children"] = append(workflowRecords(agent["children"]), children...)
	// Discovery is progress only when its results bring new contracts; that
	// is assessed once all searches of this batch have completed.
	discovery := len(children) > 0
	for _, frame := range children {
		discovery = discovery && frame["tool_id"] == "core.tools.search"
	}
	if discovery {
		agent["discovery_batch"] = M{"step_id": decision["execution_step_id"]}
	}
	delete(agent, "step_problem")
	agent["step_batch"] = M{"step_id": decision["execution_step_id"], "plan_revision": state["revision"], "complete": complete, "result": strings.TrimSpace(str(decision, "step_result")), "run_ids": runs, "invalid_calls": invalid}
	if title := str(chatExecutionPlanCurrent(state), "title"); title != "" {
		agent["current_step"] = title
	}
	if len(children) > 0 {
		details := []string{}
		for _, frame := range children {
			details = append(details, str(frame, "progress"))
		}
		live.publish(chatUpdate{Stage: "tool_execution", Message: q.contactText("Выполняю: ", "Executing: ", "正在执行：") + strings.Join(details, "\n")})
	}
	q.chatActivity(original["id"], key+":batch", "execution_batch", "Шаг плана: вызовы инструментов", M{"plan_revision": state["revision"], "step_id": decision["execution_step_id"], "calls": len(calls), "started": len(children), "invalid_calls": invalid, "step_complete": complete})
	return ""
}

// chatStepBatchSettle runs once all calls of the batch finished. It advances
// the plan only when the model declared the step complete and nothing failed.
func (q *request) chatStepBatchSettle(agent, original M) {
	batch := obj(agent, "step_batch")
	if len(batch) == 0 {
		return
	}
	delete(agent, "step_batch")
	state := obj(agent, "execution_plan")
	step := chatExecutionPlanCurrent(state)
	if step == nil || str(step, "id") != str(batch, "step_id") || state["revision"] != batch["plan_revision"] {
		return // The plan was revised while the batch ran; its results stay observations.
	}
	wanted := map[string]bool{}
	for _, id := range stringsArray(batch["run_ids"]) {
		wanted[id] = true
	}
	runs, failed := []M{}, []string{}
	for _, observation := range workflowRecords(agent["observations"]) {
		id := str(observation, "run_id")
		if !wanted[id] {
			continue
		}
		runs = append(runs, pick(observation, "run_id", "tool_id", "status", "artifact"))
		if observation["status"] != "COMPLETED" {
			failed = append(failed, str(observation, "tool_id")+": "+str(observation, "status"))
		}
	}
	if len(runs) < len(wanted) {
		failed = append(failed, "результат части вызовов не получен")
	}
	if num(batch, "invalid_calls") > 0 {
		failed = append(failed, fmt.Sprintf("отклонено вызовов: %d", int(num(batch, "invalid_calls"))))
	}
	if len(failed) > 0 {
		// Tool errors are already observations; the step state is separate input.
		agent["step_problem"] = M{"execution_step_id": step["id"], "error": "Шаг не завершён: " + strings.Join(failed, "; ") + ". Разбери ошибки вызовов в observations, выполни недостающие вызовы и заверши шаг новым батчем либо пересмотри план."}
		return
	}
	if !boolean(batch, "complete") {
		q.chatActivity(original["id"], newID(), "execution_step_enriched", "Данные текущего шага дополнены", M{"plan_revision": state["revision"], "step_id": step["id"], "runs": runs})
		return
	}
	artifact := q.chatStoreArtifact(original, "", "Результат шага: "+bounded(str(step, "title"), 180), M{"kind": chatArtifactKind, "step_id": step["id"], "result": M{"step_result": batch["result"], "runs": runs}})
	ref := workflowClone(artifact)
	ref["path"], ref["step_id"] = "/result", step["id"]
	ref["structure"] = chatResultStructure(M{"step_result": batch["result"], "runs": runs})
	obj(obj(ref, "reader"), "arguments")["path"] = "/result"
	refs := workflowClone(obj(agent, "step_artifacts"))
	if refs == nil {
		refs = M{}
	}
	refs[str(step, "id")] = ref
	agent["step_artifacts"] = refs
	state["completed"] = append(workflowRecords(state["completed"]), M{"step_id": step["id"], "result": batch["result"], "artifact": artifact})
	state["cursor"] = num(state, "cursor") + 1
	q.chatActivity(original["id"], newID(), "execution_step_completed", "Шаг плана выполнен", M{"plan_revision": state["revision"], "step_id": step["id"], "artifact": artifact, "runs": runs})
	if next := chatExecutionPlanCurrent(state); next != nil {
		agent["current_step"] = next["title"]
	}
}

// The overall goal is checked independently before the first effect. Read-only
// work may defer the check to the completion review.
func (q *request) chatStepReviewGoal(agent, original, current M, effect bool) bool {
	understanding := obj(agent, "understanding")
	if !effect && !boolean(agent, "goal_requires_revision") && !q.chatGoalReviewRequired("interpret", original, understanding, M{"action": "batch"}, nil) {
		return true
	}
	key := hash([]any{understanding, current["user_updates"], q.chatModelObjectContext(original["object_context"]), q.chatActiveSkills(agent), str(q.settings(), "ai_instructions"), q.now().Format("2006-01-02")})
	if agent["goal_review_key"] == key {
		return true
	}
	context, problem := chatReferencedContext(original["history"], understanding)
	if problem == "" {
		review := q.chatGoalReview(original, current, understanding, context, agent)
		if !boolean(review, "faithful") {
			problem = strings.Join(stringsArray(review["issues"]), "; ")
			if problem == "" {
				problem = "Понимание не соответствует исходному поручению"
			}
		}
	}
	if problem != "" {
		agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_understanding", "proposed_understanding": understanding, "error": problem})
		// A rejected interpretation cannot constrain the revised plan.
		for _, field := range []string{"understanding", "understanding_updates", "goal_reviewed", "goal_review_key"} {
			delete(agent, field)
		}
		agent["goal_requires_revision"] = true
		agent["last_problem"] = problem
		agent["replan_request"] = M{"reason": "Проверка понимания поручения: " + bounded(problem, 1500)}
		q.chatActivity(original["id"], newID(), "goal_rejected", "Понимание поручения требует исправления", M{"error": problem})
		return false
	}
	agent["goal_reviewed"], agent["goal_review_key"] = true, key
	delete(agent, "goal_requires_revision")
	return true
}

// Agent state of the removed script executor is dropped on upgrade. Its tool
// results remain observations; the model resumes the current plan step.
func (q *request) chatRetireScriptState(agent, original M) {
	found := false
	for _, field := range []string{"program", "retired_program", "program_ledger", "program_artifacts", "program_in_progress", "program_pending_corrections", "program_static_attempts", "program_completion_retries", "program_goal_review_key", "program_function", "program_disabled"} {
		if _, exists := agent[field]; exists {
			delete(agent, field)
			found = true
		}
	}
	if found {
		q.chatActivity(original["id"], newID(), "executor_upgraded", "Поручение продолжено пошаговым исполнением", M{})
	}
}

func (q *request) chatPause(agent, original M, reason string) {
	if problem := str(obj(agent, "decision_error"), "message"); problem != "" && !strings.Contains(reason, problem) {
		reason += "\n\n" + q.contactText("Последняя ошибка: ", "Latest error: ", "最近的错误：") + bounded(problem, 2000)
	}
	message := q.contactText("Выполнение приостановлено: ", "Execution paused: ", "执行已暂停：") + reason
	q.exec(`UPDATE chat_requests SET control_state='PAUSED',updated_at=now() WHERE id=$1`, original["id"])
	agent["decision_attempts"], agent["assessment_replans"] = 0, 0
	agent["last_problem"] = reason
	agent["progress_warning"] = message
	q.chatActivity(original["id"], newID(), "pause", message, M{"outcome": "paused"})
	// This path may have no further model decision or live-writer flush.
	// Commit the visible pause with its durable control state.
	q.exec(`UPDATE chat_request_live SET revision=revision+1,stage='tools',message=$2,updated_at=now() WHERE request_id=$1`, original["id"], message)
}
