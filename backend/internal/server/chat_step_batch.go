package server

import (
	"fmt"
	"slices"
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
	chatBatchContinuationLimit = 3
)

const chatStepPrompt = `Исполнение: если execution_plan ещё не принят и цель не достигнута, верни action=plan с understanding и известными этапами execution_plan:[{id:"research",title:"Изучить данные",expected_result:"Достаточные факты и ссылки"},{id:"deliver",title:"Создать результат",expected_result:"Результат сохранён и показан"}]. Каждый шаг имеет проверяемый expected_result; порядок и курсор хранит ядро. Не выдумывай неизвестные промежуточные этапы: после получения данных можно явно поручить планирование следующего батча. Чтение навыков и справочников — action=prepare_skills перед предметным шагом. understanding содержит всю цель и перечисленные критерии поручения.
При принятом плане спланируй батч текущего execution_step: action=batch, execution_step_id=его id, calls — до 8 независимых вызовов [{tool_id,arguments,require_review?}] с точными tool_id из tools и arguments по input_schema. Зависимые вызовы планируй по результатам предыдущего батча. Не повторяй завершённые вызовы и не создавай заново готовые результаты.
Последний этап каждого батча обязателен и задаётся в finish до запуска вызовов. finish:{action:"verify",achievements:["Точно перечисленное ожидаемое достижение","Другой конкретный результат"]} означает: после вызовов ядро запросит у отдельной модели проверку только перечисленных достижений по фактическим результатам. Не придумывай проверку после выполнения; перечисли ожидаемые результаты заранее и охвати expected_result текущего шага. Проверяющая модель не выбирает, что проверять. Только подтверждение всех перечисленных достижений завершает шаг.
Если промежуточные этапы пока неизвестны и после вызовов нужно спланировать следующий батч, последний этап — finish:{action:"plan_next_batch",instruction:"Что конкретно спланировать по полученным результатам"}. Это задание следующему запросу модели, а не утверждение о достижении цели. Батч получает данные, затем ядро вызывает планирование следующего батча того же шага с этим заданием и результатами. План и выполненные действия сохраняются.
Если expected_result уже подтверждён observations, active_skills, skill_resources или context_preparation, спланируй проверку без повторного чтения: action=batch, execution_step_id=execution_step.id, calls:[], finish:{action:"verify",achievements:["Уже полученный ожидаемый результат"]}. Ресурс с status=loaded, offset=0 и next_offset=null прочитан целиком. batch_verification содержит проверки по achievement_id; при not_met/unknown устрани только указанное недостающее, не расширяй список критериев. Не используй step_complete: шаг завершает ядро по проверке finish.
Фоновая обработка (индексация, анализ, синхронизация) продолжается после ответа. Если инструмент лишь ставит работу в очередь (так сказано в его контракте или результате, например completed=false), expected_result шага — подтверждённая постановка в очередь и способ узнать прогресс; не обещай в нём завершения фоновой обработки, не жди её и не опрашивай статус повторно, если пользователь прямо не просил дождаться. Если принятый expected_result требует завершения поставленной в очередь работы, верни action=plan с исправленным шагом и replan_reason.
Не выдумывай ID, адреса, ссылки и результаты. Если инструмента нет в tools, найди его через core.tools.search и задай finish=plan_next_batch, чтобы следующий батч использовал фактический контракт. Если данные опровергли план, верни action=plan с исправленным оставшимся execution_plan и replan_reason, сохранив завершённый префикс или опустив его. Донасыщение само по себе не является перепланированием.
Донасыщение: prepare_skills вызывает известные ядерные функции чтения навыков и файлов; prepare_context читает память и рабочий контекст. Они сохраняют план и текущий шаг. Если шаг невозможно выполнить из-за подтверждённого препятствия, верни answer с completion.status=blocked и конкретной причиной. После проверки последнего шага ядро запрашивает итог по всей цели: answer с achieved по фактам либо новый execution_plan с replan_reason для недостающего.
Изменяющий инструмент выполняется, только если требуемый им флаг (requires_permission) установлен в контексте чата проверкой понимания поручения по явной просьбе пользователя; иначе вызов отклоняется с названием инструмента и флага. Внутренние действия (рабочая память, предпросмотр, временные файлы) флага не требуют. Для согласования конкретных параметров используй require_review или core.review.
decision_error означает отказ схемы или проверки решения до исполнения: разбери previous_response вместе с message и исправь указанное нарушение в текущем шаге.
Если инспектор вернул score, оцени прогресс по версиям одного слайда. При указании repair_guidance об остановке оставь последнюю версию, включи замечания в итог и переходи к запрошенному показу или экспорту.
Рабочий черновик, сохранённый пользовательский файл и предпросмотр подтверждаются отдельными результатами. Для показа используй инструмент с preview_format из фактического каталога; чтение документа возвращает данные, но не показывает страницы. Инструментам с context_id/context_revision передавай ссылку на сохранённую запись рабочего контекста вместо повторения всего содержимого. files содержит метаданные реально загруженных или созданных файлов; их id подходит для file_id. ID записи памяти нельзя передавать как file_id или использовать для download_url; ссылку бери только из результата инструмента. Шаг показа не может состоять из ответа без вызова инструмента показа.
input.artifacts — словарь ссылок на результаты завершённых шагов по execution_step_id (step_artifacts): id, revision, path и structure сохранённой записи. Для полного сохранённого ответа используй core.execution.result с run_id из observations. Не придумывай ключи и идентификаторы.
При продолжении continuation содержит выбранное прежнее поручение: исходную цель, прежний execution_plan с прогрессом и последний отказ. Используй уже восстановленные active_skills и ссылки artifacts. Предыдущий план является контекстом: при просьбе продолжить планируй только оставшуюся работу, без автоматического повтора прежних изменений.
skill_resources содержит прочитанные ресурсы {file_id,skill_id,status,result:{path,text,next_offset,...}}. Применяй их инструкции; file_id ресурса передавай инструментам плагинов напрямую. Не создавай отдельный шаг проверки их загрузки.`

func chatStepEffects(tool, args M) bool {
	return chatToolHasSideEffects(tool, args) || strings.HasPrefix(str(tool, "id"), "mcp.") || strings.HasPrefix(str(tool, "id"), "mcp:")
}

func chatBatchEmptyHandoffAllowed(next M) bool {
	if boolean(next, "empty_handoff") {
		return false
	}
	for _, result := range workflowRecords(next["previous_runs"]) {
		if !boolean(result, "reused") {
			return true
		}
	}
	return false
}

// An index already read at an explicit current revision is an available
// result, not a new operation or a failed attempt to obtain missing data.
// Never reuse it after mutation, across sessions, or for implicit revisions.
func (q *request) chatReusableContextIndex(original, call M, observations []M) M {
	args := obj(call, "arguments")
	if call["tool_id"] != "core.chat_context.read" || !validUUID(str(args, "id")) || num(args, "revision") <= 0 {
		return nil
	}
	for i := len(observations) - 1; i >= 0; i-- {
		prior := observations[i]
		result := obj(prior, "result")
		if prior["tool_id"] != call["tool_id"] || prior["status"] != "COMPLETED" || hash(prior["arguments"]) != hash(args) || !validUUID(str(prior, "run_id")) || result["value"] != nil || len(obj(result, "overview")) == 0 || str(result, "id") != str(args, "id") || num(result, "revision") != num(args, "revision") {
			continue
		}
		if len(q.rows(`SELECT id FROM chat_context_items WHERE id=$1 AND session_id=$2 AND revision=$3`, args["id"], q.previewSession(original), args["revision"])) == 0 {
			return nil
		}
		ref := pick(prior, "run_id", "tool_id", "status", "artifact")
		ref["reused"] = true
		return ref
	}
	return nil
}

// An effect that already completed with identical arguments is never
// started again. Reusing its result lets the step proceed instead of failing
// the whole batch on a rejected repeat. Failed or uncertain runs are not
// reused: chatToolRepeatProblem still governs them.
func chatCompletedEffectResult(call, tool M, observations []M) M {
	args := obj(call, "arguments")
	if tool == nil || !chatToolHasSideEffects(tool, args) || chatDraftRevisionSuperseded(args, observations) {
		return nil
	}
	for i := len(observations) - 1; i >= 0; i-- {
		prior := observations[i]
		if prior["tool_id"] != call["tool_id"] || hash(prior["arguments"]) != hash(args) || prior["status"] == "invalid_call" {
			continue
		}
		if prior["status"] != "COMPLETED" || !validUUID(str(prior, "run_id")) {
			return nil
		}
		ref := pick(prior, "run_id", "tool_id", "status", "artifact")
		ref["reused"] = true
		ref["note"] = "Выполнено ранее с теми же аргументами; повторный запуск не нужен"
		return ref
	}
	return nil
}

func chatDraftRevisionSuperseded(args M, observations []M) bool {
	resource, revision := str(args, "resource_id"), num(args, "draft_revision")
	if resource == "" || revision <= 0 {
		return false
	}
	return slices.ContainsFunc(observations, func(observation M) bool {
		result := obj(observation, "result")
		return observation["status"] == "COMPLETED" && str(result, "resource_id") == resource &&
			num(result, "draft_revision") > revision
	})
}

// chatStepBatchAccept starts the calls of one batch for the current step.
// A returned problem means the decision was rejected before any call started.
func (q *request) chatStepBatchAccept(decision, env, step, run, agent, current M, catalog []M, live *chatLiveWriter, key string, trace *chatBatchTrace) (batchProblem string) {
	original := obj(env, "original")
	state := obj(agent, "execution_plan")
	var rejected []M
	defer func() {
		if batchProblem == "" && len(rejected) == 0 {
			return
		}
		step := chatExecutionPlanCurrent(state)
		details := M{"chat_request_id": original["id"], "batch_key": key, "plan_revision": state["revision"],
			"planned_step": pick(step, "id", "title", "expected_result", "tool_id"), "submitted_step_id": decision["execution_step_id"],
			"batch_error": batchProblem, "rejected_calls": rejected}
		exchangeID := trace.saveRejection(details)
		q.chatActivity(original["id"], key+":rejection", "batch_rejected", "Отклонены вызовы инструментов", M{
			"step_id": decision["execution_step_id"], "batch_key": key, "llm_exchange_id": exchangeID,
			"rejected_call_count": len(rejected), "batch_error": bounded(batchProblem, 1000)})
	}()
	if len(state) == 0 {
		return "Сначала сформируй и прими полный execution_plan через action=plan"
	}
	if problem := chatExecutionPlanStepProblem(decision, state); problem != "" {
		return problem
	}
	calls := workflowRecords(decision["calls"])
	// A declared parent step keeps its call. The batch that takes another
	// changing call, or a tool of the following agents, is rejected once with
	// the rule: the plan stays, and the step is finished or handed over. A
	// returned plan let the local model declare a blocker instead (lab).
	if excess := chatDeclaredCallExcess(chatExecutionPlanCurrent(state), calls, catalog, chatReservedAgentTools(state)); excess != "" && chatFirstDeclaredCallReturn(agent, chatExecutionPlanCurrent(state)) {
		current := chatExecutionPlanCurrent(state)
		q.chatActivity(original["id"], newID(), "plan_structure_rejected", "Батч шага родителя возвращён модели", M{"step_id": current["id"], "declared": str(current, "tool_id"), "call": excess})
		return fmt.Sprintf("Шаг «%s» родителя состоит из вызова %s. Вызов %s — другой изменяющий вызов или инструмент агентов следующих шагов; здесь его выполнять нельзя. Верни батч этого шага без него и заверши шаг finish=verify с ожидаемым результатом шага.", bounded(str(current, "title"), 120), str(current, "tool_id"), excess)
	}
	complete := boolean(decision, "step_complete")
	finish := obj(decision, "finish")
	finish = workflowClone(finish)
	if _, supplied := decision["finish"]; supplied {
		if problem := workflowSchemaProblem(chatBatchFinishSchema(), finish); problem != "" {
			return "Последний этап батча finish: " + problem
		}
		complete = finish["action"] == "verify"
	}
	if finish["action"] == "plan_next_batch" && chatBatchVerificationDue(agent) {
		return "Проверка текущего шага уже обязательна: задай finish=verify с expected_result принятого шага; при необходимости включи исправляющие вызовы в этот батч. Дальнейшее plan_next_batch до проверки недопустимо."
	}
	if finish["action"] == "verify" {
		finish["achievements"] = chatBatchStepAchievements(finish["achievements"], chatExecutionPlanCurrent(state))
	}
	if len(calls) > chatBatchCallLimit {
		return fmt.Sprintf("Батч содержит не более %d независимых вызовов; зависимые вызовы выполняй следующим батчем", chatBatchCallLimit)
	}
	priorContinuation := obj(agent, "batch_continuation")
	emptyHandoff := len(calls) == 0 && finish["action"] == "plan_next_batch" && chatBatchEmptyHandoffAllowed(priorContinuation)
	if len(calls) == 0 && !complete && !emptyHandoff {
		return "Пустой батч без проверки не продвигает работу: добавь вызовы инструментов или задай finish=verify с перечисленными достижениями"
	}
	if len(finish) == 0 && complete && len(calls) == 0 && strings.TrimSpace(str(decision, "step_result")) == "" {
		return "Шаг без вызовов инструментов завершается только с step_result по фактическим данным"
	}
	if len([]rune(str(decision, "step_result"))) > chatStepResultLimitInRunes {
		return fmt.Sprintf("step_result ограничен %d символами; большие данные сохраняй в рабочем контексте", chatStepResultLimitInRunes)
	}
	if problem := chatBatchContextDependencyProblem(calls, catalog); problem != "" {
		return problem
	}
	for _, call := range calls {
		if tool := chatCatalogTool(catalog, str(call, "tool_id")); tool != nil {
			q.chatSkillArgumentDefaults(workflowRecords(agent["skills"]), obj(tool, "input_schema"), obj(call, "arguments"))
		}
	}
	if problem := chatRejectedReadBatchReplay(M{"execution_step_id": decision["execution_step_id"], "calls": calls}, agent, catalog); problem != "" {
		return problem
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
	reused := []M{}
	for i, call := range calls {
		if previous := q.chatReusableContextIndex(original, call, seen); previous != nil {
			reused = append(reused, previous)
			q.chatActivity(original["id"], key+fmt.Sprint(":reuse:", i), "result_reused", "Использован ранее полученный индекс рабочего контекста", previous)
			continue
		}
		if previous := chatCompletedEffectResult(call, chatCatalogTool(catalog, str(call, "tool_id")), seen); previous != nil {
			reused = append(reused, previous)
			q.chatActivity(original["id"], key+fmt.Sprint(":reuse:", i), "result_reused", "Действие уже выполнено с теми же аргументами; использован его результат", previous)
			continue
		}
		live.publish(chatUpdate{Stage: "tool_preparation", Message: q.contactText("Готовлю вызов: ", "Preparing call: ", "正在准备调用：") + q.chatCallProgress(call, catalog, observations)})
		actual := pick(call, "tool_id", "arguments", "require_review")
		if tool := chatCatalogTool(catalog, str(call, "tool_id")); strings.HasPrefix(str(tool, "id"), "mcp:") || strings.HasPrefix(str(tool, "id"), "mcp.") {
			actual["require_review"] = true
		}
		frame, problem := q.chatStartTool(actual, env, step, run, seen, key+fmt.Sprint(":", i), current, true)
		if problem != "" {
			invalid++
			rejected = append(rejected, M{"call_number": i + 1, "tool_id": call["tool_id"], "arguments": actual["arguments"],
				"error": problem, "input_schema": chatCatalogTool(catalog, str(call, "tool_id"))["input_schema"]})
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
	agent["step_batch"] = M{"step_id": decision["execution_step_id"], "plan_revision": state["revision"], "complete": complete, "result": strings.TrimSpace(str(decision, "step_result")), "run_ids": runs, "reused_reads": reused, "invalid_calls": invalid, "finish": workflowClone(finish), "empty_handoff": emptyHandoff}
	if emptyHandoff {
		obj(agent, "step_batch")["continuation_runs"] = priorContinuation["previous_runs"]
	}
	delete(agent, "batch_continuation")
	delete(agent, "batch_assessment_ready")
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
	q.chatActivity(original["id"], key+":batch", "execution_batch", "Шаг плана: вызовы инструментов", M{"plan_revision": state["revision"], "step_id": decision["execution_step_id"], "calls": len(calls), "started": len(children), "invalid_calls": invalid, "step_complete": complete, "finish": finish})
	return ""
}

// A normalization may change the revision even when the model supplied no
// patch. Its consumers must use the actual context_ref of a completed batch.
func chatBatchContextDependencyProblem(calls, catalog []M) string {
	reads, writes := map[string]int{}, map[string]bool{}
	for _, call := range calls {
		args, id := obj(call, "arguments"), str(call, "tool_id")
		contextID := str(args, "context_id")
		mutation := args["context_patch"] != nil || str(chatCatalogTool(catalog, id), "context_patch_output") != ""
		if id == "core.chat_context.save" || id == "core.chat_context.patch" || id == "core.chat_context.read" {
			contextID = str(args, "id")
			mutation = id != "core.chat_context.read"
		}
		if contextID != "" {
			reads[contextID]++
			writes[contextID] = writes[contextID] || mutation
		}
	}
	for id, count := range reads {
		if count > 1 && writes[id] {
			return "Зависимые обращения к рабочему контексту нельзя выполнять в одном батче: дождись изменения или инспекции и используй фактическую context_ref в следующем батче"
		}
	}
	return ""
}

// chatStepBatchSettle runs once all calls of the batch finished. It advances
// the plan only after its planned achievement verification and successful calls.
// Persisted legacy decisions retain their former completion semantics.
func (q *request) chatStepBatchSettle(agent, original M) {
	batch := obj(agent, "step_batch")
	if len(batch) == 0 {
		return
	}
	state := obj(agent, "execution_plan")
	step := chatExecutionPlanCurrent(state)
	if step == nil || str(step, "id") != str(batch, "step_id") || state["revision"] != batch["plan_revision"] {
		delete(agent, "step_batch")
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
	runs = append(runs, workflowRecords(batch["reused_reads"])...)
	if num(batch, "invalid_calls") > 0 {
		failed = append(failed, fmt.Sprintf("отклонено вызовов: %d", int(num(batch, "invalid_calls"))))
	}
	finish := obj(batch, "finish")
	if finish["action"] == "plan_next_batch" {
		checkpoint := obj(agent, "batch_checkpoint")
		count := 0
		if checkpoint["step_id"] == step["id"] && checkpoint["plan_revision"] == state["revision"] {
			count = int(num(checkpoint, "continuations"))
		}
		agent["batch_checkpoint"] = M{"step_id": step["id"], "plan_revision": state["revision"], "continuations": count + 1}
	}
	if finish["action"] == "verify" {
		delete(agent, "batch_checkpoint")
		checks, verified := q.chatVerifyBatchAchievements(agent, original, batch)
		agent["batch_verification"] = M{"execution_step_id": step["id"], "achievements": finish["achievements"], "checks": checks, "verified": verified}
		q.chatActivity(original["id"], newID(), "batch_verification", "Проверены запланированные достижения батча", workflowClone(obj(agent, "batch_verification")))
		if !verified {
			failed = append(failed, "Перечисленные достижения батча пока не подтверждены; смотри batch_verification.checks")
		} else {
			facts := []string{}
			for _, result := range checks {
				facts = append(facts, str(result, "achievement")+": "+str(result, "evidence"))
			}
			batch["result"] = bounded(strings.Join(facts, "\n"), chatStepResultLimitInRunes)
		}
	}
	delete(agent, "step_batch")
	if finish["action"] == "plan_next_batch" {
		priorRuns := runs
		if boolean(batch, "empty_handoff") {
			priorRuns = workflowRecords(batch["continuation_runs"])
		}
		agent["batch_continuation"] = M{"execution_step_id": step["id"], "instruction": finish["instruction"], "previous_runs": priorRuns, "empty_handoff": boolean(batch, "empty_handoff"), "errors": failed}
		q.chatActivity(original["id"], newID(), "batch_planning_requested", "Запрошено планирование следующего батча", workflowClone(obj(agent, "batch_continuation")))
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
	if finish["action"] == "verify" && len(obj(agent, "replan_request")) == 0 {
		agent["batch_assessment_ready"] = true
		agent["verified_batch_checkpoint"] = workflowClone(obj(agent, "batch_verification"))
		agent["assessment_replans"] = 0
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
