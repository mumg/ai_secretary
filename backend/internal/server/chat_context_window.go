package server

import (
	"encoding/json"
	"fmt"
	"math"
	"unicode/utf8"
)

func chatTokenExcerpt(text string, budget int) (string, bool) {
	fits := func(value string) bool { return (genericTokenCount(value)*5+3)/4 <= budget }
	if fits(text) {
		return text, false
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	excerpt := func(n int) string {
		if n == 0 {
			return ""
		}
		left := (n + 1) / 2
		right := n / 2
		return string(runes[:left]) + "\n[…]\n" + string(runes[len(runes)-right:])
	}
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(excerpt(mid)) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return excerpt(lo), true
}
func chatHistoryTokenIndex(history any, budget int) []M {
	rows := fitChatHistory(history)
	out := make([]M, 0, len(rows))
	per := max(1, budget/max(1, len(rows)))
	for _, record := range rows {
		row := workflowClone(record)
		if text, cut := chatTokenExcerpt(str(row, "content"), per); cut {
			row["content"], row["content_truncated"] = text, true
		}
		out = append(out, row)
	}
	return out
}

func chatEssentialContextTool(id string) bool {
	if chatPlannerContextRead(id) || chatSkillPreparationTool(id) {
		return true
	}
	switch id {
	case "core.files.list", "core.files.read_text", "core.chat_context.save", "core.chat_context.patch", "core.chat_context.remember", "core.tools.search":
		return true
	}
	return false
}

// Only model-visible copies are shortened. Full sources, accepted goals and
// workflow observations stay durable and addressable through their readers.
func packChatInput(input M, system string, schema json.RawMessage, contextTokens, outputTokens int, observedRatios ...float64) (M, error) {
	ratio := 0.0
	if len(observedRatios) > 0 {
		ratio = observedRatios[0]
	}
	return packChatInputWithTools(input, system, schema, contextTokens, outputTokens, 0, ratio, false)
}

func chatInputTokens(input M, system string, schema json.RawMessage, observedRatio float64) int {
	text, _ := llmUserContent(input)
	n, size := llmInputEstimate([]M{{"role": "system", "content": system}, {"role": "user", "content": text}}, schema)
	if observedRatio > 0 {
		n = max(n, int(math.Ceil(float64(size)*observedRatio))+512)
	}
	return n
}

// fitTokens is the budget of the input in estimated tokens. Zero takes the
// window less the reply reserve one to one; the chat prices it by the counts
// the server gave for the model, and then only the fit is priced: the shares
// of optional material keep their relation to the window.
func packChatInputWithTools(input M, system string, schema json.RawMessage, contextTokens, outputTokens, fitTokens int, observedRatio float64, keepTools bool) (M, error) {
	user := workflowClone(input)
	preferred := stringSet{}
	for _, id := range stringsArray(user["preferred_tool_ids"]) {
		preferred[id] = true
	}
	reserve := outputTokens
	if reserve <= 0 {
		reserve = max(512, contextTokens/8)
	}
	limit := contextTokens - reserve - 64
	if fitTokens > 0 {
		limit = fitTokens - 64
	}
	measure := func() int {
		return chatInputTokens(user, system, schema, observedRatio)
	}
	// The window record is part of the input: its result fields are present
	// from the start, so writing them cannot push a fitted input past the limit.
	window := M{"context_tokens": contextTokens, "output_tokens_reserved": reserve, "packing_tokens": limit + 64, "input_tokens_before": measure(), "reader": "core.chat_context.read_message", "input_tokens_estimated": 0, "compacted": false}
	user["context_window"] = window
	if coverage := chatKnowledgeSourceCoverage(workflowRecords(user["observations"])); len(coverage) > 0 {
		user["source_coverage"] = coverage
	}
	chatIndexPriorBatchRationale(user)
	if str(user, "pipeline_phase") == "assessment" || boolean(user, "completion_review") || boolean(user, "batch_achievement_review") {
		rows := workflowRecords(user["observations"])
		for _, row := range rows {
			chatCompactKnowledgeFacetCards(row)
		}
		if len(rows) > 0 {
			user["observations"] = rows
			chatIndexFacetInstructions(user, rows)
			chatIndexFacetReadbacks(user, rows)
		}
	}
	chatClosedSourcePageView(user)
	if rows := workflowRecords(user["observations"]); len(rows) > 1 {
		chatDeduplicateObservationBodies(rows)
		user["observations"] = rows
	}
	// Conversation history is an index into sources, not an ever-growing
	// document pasted into every planning call. Message indexes stay stable.
	for _, key := range []string{"history", "referenced_context", "dialogue"} {
		if rows := workflowRecords(user[key]); len(rows) > 0 {
			user[key] = chatHistoryTokenIndex(rows, contextTokens/16)
		}
	}
	// The request is the goal of this execution: shorten it only when no
	// optional or addressable section can shrink further, and only by the
	// actual excess instead of the halving share of optional material.
	cutRequest := func() bool {
		changed := false
		for _, key := range []string{"user_request", "query"} {
			excess := measure() - limit
			if excess <= 0 {
				break
			}
			if text, cut := chatTokenExcerpt(str(user, key), max(1, llmTokenSize(str(user, key))-excess-64)); cut {
				user[key], user[key+"_truncated"] = text, true
				changed = true
			}
		}
		return changed
	}
	// Allocate a variable fraction of the actual runner context, then reduce
	// optional material until the complete prompt, schema and reply reserve fit.
	for share := max(64, contextTokens/4); measure() > limit && share >= 1; share /= 2 {
		changed := false
		for _, key := range []string{"conversation_memory", "recalled_context"} {
			state := obj(user, key)
			field := "entries"
			if key == "recalled_context" {
				field = "items"
			}
			entries := workflowRecords(state[field])
			for len(entries) > 0 && llmTokenSize(entries) > share {
				entries = entries[:len(entries)-1]
				state["omitted_entries"] = num(state, "omitted_entries") + 1
				changed = true
			}
			if len(state) > 0 {
				state[field] = entries
			}
		}
		// Addressable material goes first: stored results, optional tool
		// contracts and the source object can be read again by reference. Keep
		// the newest observation intact, especially a freshly read source page.
		// Preparation reads are newest-first, unlike workflow observations.
		// Their bodies used to bypass this budget entirely.
		preparation := workflowRecords(user["context_preparation"])
		for i := len(preparation) - 1; i > 0 && measure() > limit; i-- {
			row := preparation[i]
			if boolean(row, "context_compacted") || !chatPlannerContextRead(str(row, "tool_id")) {
				continue
			}
			if llmTokenSize(row["result"]) > max(1, share/max(1, len(preparation))) {
				row["result"] = chatPreparationContextIndex(row)
				row["context_compacted"] = true
				user["context_preparation"] = preparation
				changed = true
			}
		}
		if !keepTools && measure() > limit {
			tools := workflowRecords(user["tools"])
			for i := len(tools) - 1; i >= 0 && measure() > limit; i-- {
				if !chatEssentialContextTool(str(tools[i], "id")) && !preferred[str(tools[i], "id")] {
					tools = append(tools[:i], tools[i+1:]...)
					user["tools"] = tools
					user["catalog_partial"] = true
					changed = true
				}
			}
		}
		if measure() > limit && len(obj(user, "batch_verification")) > 0 && hash(user["batch_verification"]) == hash(user["verified_batch_checkpoint"]) {
			user["batch_verification"] = M{"same_as": "/verified_batch_checkpoint"}
			changed = true
		}
		if measure() > limit && len(workflowRecords(user["active_skills"])) > 0 && len(workflowRecords(user["available_skills"])) > 0 {
			user["available_skills"] = []M{}
			user["available_skills_reader"] = M{"tool_id": "core.skills.list", "arguments": M{}}
			changed = true
		}
		if measure() > limit {
			index := workflowRecords(user["working_context"])
			for i, entry := range index {
				if entry["overview"] != nil || entry["summary"] != nil {
					index[i] = pick(entry, "id", "revision", "kind", "title", "updated_at")
					changed = true
				}
			}
			if len(index) > 0 {
				user["working_context"] = index
				user["working_context_reader"] = M{"tool_id": "core.chat_context.list", "arguments": M{}}
			}
		}
		// A completed step's prose is a model claim, not primary evidence.
		// Its immutable artifact keeps the full result available by revision.
		plan := obj(user, "execution_plan")
		completedRows := workflowRecords(plan["completed"])
		if len(completedRows) > 0 {
			plan["completed"] = completedRows
			user["execution_plan"] = plan
		}
		for _, completed := range completedRows {
			if measure() <= limit {
				break
			}
			reader := obj(obj(completed, "artifact"), "reader")
			if str(reader, "tool_id") != "" && llmTokenSize(completed["result"]) > 256 {
				delete(completed, "result")
				completed["result_content_included"] = false
				changed = true
			}
		}
		rows := workflowRecords(user["observations"])
		if len(rows) > 0 {
			user["observations"] = rows
		}
		// Keep requested facet facts ahead of addressable intermediate material.
		// If they still cannot fit, retain their readers under the same budget.
		for priority := 0; priority < 3 && measure() > limit; priority++ {
			if priority == 2 {
				changed = chatIndexFacetInstructions(user, rows) || changed
			}
			for i := 0; i < len(rows)-1 && measure() > limit; i++ {
				row := rows[i]
				facet := row["tool_id"] == "core.knowledge.objects" && str(obj(row, "arguments"), "aspect") != "" && len(workflowRecords(obj(row, "result")["items"])) > 0
				if boolean(row, "context_compacted") || facet != (priority > 0) {
					continue
				}
				if priority == 1 {
					changed = chatCompactKnowledgeFacetCards(row) || changed
					continue
				}
				if llmTokenSize(row["result"]) > max(1, share/max(1, len(rows))) && validUUID(str(row, "run_id")) {
					sourceRun := str(row, "run_id")
					if row["tool_id"] == "core.execution.result" {
						sourceRun = str(obj(row, "arguments"), "run_id")
					}
					if row["tool_id"] == "core.chat_context.read_message" {
						page := pick(obj(row, "result"), "request_id", "field", "sha256", "offset", "next_offset", "total_chars", "has_more")
						page["stored"], page["reader"] = true, "core.chat_context.read_message"
						row["result"] = page
					} else {
						result := chatResultControlFacts(obj(row, "result"))
						result["stored"], result["reader"], result["run_id"] = true, "core.execution.result", sourceRun
						result["instruction"] = "Результат сохранён; context_ref и счётчики остаются фактическими. Детали читайте по исходному run_id."
						row["result"] = result
					}
					row["context_compacted"] = true
					changed = true
				}
			}
		}

		// Large source-object content is also addressable via core.context.refresh.
		if measure() > limit && len(obj(user, "object_context")) > 0 {
			object := obj(user, "object_context")
			if llmTokenSize(object) > share {
				user["object_context"] = M{"type": object["type"], "id": object["id"], "context_compacted": true, "reader": "core.context.refresh"}
				changed = true
			}
		}
		if state := obj(user, "task_context"); len(state) > 0 {
			ids := stringsArray(state["source_requests"])
			if llmTokenSize(ids) > share && len(ids) > 2 {
				state["source_requests"] = []string{ids[0], ids[len(ids)-1]}
				state["source_index_truncated"] = true
				changed = true
			}
		}
		tasks := workflowRecords(user["previous_tasks"])
		for _, task := range tasks {
			if llmTokenSize(task) > max(1, share/max(1, len(tasks))) {
				delete(task, "plan")
				delete(task, "understanding")
				ids := stringsArray(task["source_requests"])
				if len(ids) > 2 {
					task["source_requests"] = []string{ids[0], ids[len(ids)-1]}
					task["source_index_truncated"] = true
				}
				changed = true
			}
		}
		if len(tasks) > 0 {
			user["previous_tasks"] = tasks
		}
		for _, key := range []string{"history", "referenced_context", "dialogue"} {
			rows := workflowRecords(user[key])
			if len(rows) == 0 || measure() <= limit {
				continue
			}
			per := max(1, share/len(rows))
			for _, row := range rows {
				if text, cut := chatTokenExcerpt(str(row, "content"), per); cut {
					row["content"], row["content_truncated"] = text, true
					changed = true
				}
			}
			user[key] = rows
		}
		if !changed {
			break
		}
	}
	// What must stay still exceeds the window. The decision is taken with
	// what is known to fit and is told what was left out.
	if measure() > limit {
		chatMinimalChatContext(user, window, func() bool { return measure() <= limit }, keepTools)
	}
	cutToLimit := func() {
		for attempt := 0; attempt < 3 && measure() > limit && cutRequest(); attempt++ {
		}
	}
	cutToLimit()
	window["input_tokens_estimated"] = measure()
	window["compacted"] = num(window, "input_tokens_before") > num(window, "input_tokens_estimated")
	// Writing the result above may push an input that fit exactly past the
	// limit; it is cut by the remaining excess, not failed.
	cutToLimit()
	window["input_tokens_estimated"] = measure()
	if measure() > limit {
		return nil, &llmFailure{terminal: true, contextLimit: true, message: fmt.Sprintf("Не удалось собрать контекст AI-чата в текущем бюджете: оценка входа %d токенов, резерв ответа %d, бюджет %d. Исходная цель и сохранённые результаты не изменены.", measure(), reserve, contextTokens)}
	}
	return user, nil
}
func chatDeliveredRanges(input M) []M {
	spans := []M{}
	add := func(source M, text string, cut bool, offset int) {
		if !cut && validUUID(str(source, "request_id")) {
			span := pick(source, "request_id", "field", "sha256")
			span["offset"], span["end"] = offset, min(int(num(source, "total_chars")), offset+utf8.RuneCountInString(text))
			spans = append(spans, span)
		}
	}
	for _, key := range []string{"user_request", "query"} {
		if text, ok := input[key].(string); ok {
			add(obj(input, "request_source"), text, boolean(input, key+"_truncated"), 0)
		}
	}
	for _, key := range []string{"history", "referenced_context", "dialogue"} {
		for _, row := range workflowRecords(input[key]) {
			add(obj(row, "source"), str(row, "content"), boolean(row, "content_truncated"), 0)
		}
	}
	for _, row := range workflowRecords(input["observations"]) {
		if row["tool_id"] == "core.chat_context.read_message" && row["status"] == "COMPLETED" && !boolean(row, "context_compacted") {
			page := obj(row, "result")
			add(page, str(page, "text"), false, int(num(page, "offset")))
		}
	}
	return spans
}
func (q *request) chatLLMInput(call AnalysisRequest, cfg M, outputTokens int) (any, string, error) {
	// A delegated call already has its explicitly selected evidence. Adding
	// session memory here would silently reintroduce the parent's context.
	if call.scopedAgent {
		return call.Input, call.Prompt, nil
	}
	artifactCall := call.Purpose == "artifact_plan" || call.Purpose == "artifact_generate"
	if call.Schema == "ChatCompaction" || (!chatPurpose(call.Purpose) && !artifactCall) || q.workflowRun == nil || q.workflowRun["object_type"] != "chat" || !validUUID(str(q.workflowRun, "object_id")) {
		return call.Input, call.Prompt, nil
	}
	row := q.get("chat_requests", str(q.workflowRun, "object_id"))
	input := workflowClone(obj(M{"input": call.Input}, "input"))
	if len(input) == 0 {
		return call.Input, call.Prompt, nil
	}
	system := call.Prompt
	if _, present := input["editor_changes"]; !present {
		input["editor_changes"] = q.chatEditorChanges(row)
	}
	if len(obj(input, "editor_changes")) > 0 {
		system += "\n" + chatEditorChangesInstruction
	} else {
		delete(input, "editor_changes")
	}
	if artifactCall {
		return input, system, nil
	}
	if chatPipelineSchemaPhase(call.Schema, input) == "assessment" || call.Schema == "ChatBatchAchievementReview" || call.Schema == "ChatCompletionReview" {
		if tools, present := input["tools"]; present {
			// Also normalize envelopes saved before phase-specific contracts.
			// Do this before fitting evidence: unused execution details must not
			// evict the facts the assessor is supposed to verify.
			input["tools"] = chatDecisionTools(workflowRecords(tools), "assessment", M{}, row)
		}
	}
	input["request_source"] = chatMessageSource(row, "query")
	chatModelExecutionTimeline(input, row)
	updates := workflowRecords(workflowClone(M{"updates": row["user_updates"]})["updates"])
	for index, update := range updates {
		update["source"] = M{"request_id": row["id"], "field": "user_update", "update_index": index}
	}
	if len(updates) > 0 {
		input["user_updates"] = updates
	}
	input["task_context"] = q.chatTaskSnapshot(row)
	input["conversation_memory"] = q.chatDecisionContext(row)
	if _, present := input["current_previews"]; !present {
		input["current_previews"] = q.chatPreviewContext(row)
	}
	if _, present := input["working_context"]; !present {
		input["working_context"] = q.chatContextIndex(row)
	}
	if _, present := input["available_skills"]; present {
		selection := workflowClone(input)
		selection["session_id"] = row["session_id"]
		input["available_skills"] = q.chatSkillCandidates(selection, str(obj(input, "task_context"), "goal")+" "+str(input, "user_request"), 8)
	}
	if _, present := input["active_skills"]; present {
		agent := M{"skills": input["active_skills"]}
		q.chatApplySkillPreferences(row, agent)
		input["active_skills"] = q.chatActiveSkills(agent)
	}
	if _, present := input["skill_resource_refs"]; present {
		review := call.Schema == "ChatBatchAchievementReview" || call.Schema == "ChatCompletionReview"
		if review {
			claims := string(workflowJSON(pick(input, "achievements_to_verify", "proposed_decision", "execution_step")))
			input["skill_resources"] = q.chatSkillResourceEvidence(input["skill_resource_refs"], workflowRecords(input["active_skills"]), claims)
		} else {
			input["skill_resources"] = q.chatSkillResourceContext(input["skill_resource_refs"], workflowRecords(input["active_skills"]))
		}
	}
	if _, present := input["active_skills"]; present && chatStepResponseSchema(call.Schema) && chatPipelineSchemaPhase(call.Schema, input) != "execution" {
		// Only the steps that carry the work out need the method itself.
		skills, resources := chatPlanningSkillView(workflowRecords(input["active_skills"]), workflowRecords(input["skill_resources"]), q.chatPlanningBrief)
		input["active_skills"] = skills
		if _, present := input["skill_resources"]; present {
			input["skill_resources"] = resources
		}
	}

	if boolean(input, "classification_only") {
		input["previous_tasks"] = q.chatPriorTasks(row)
	}
	if call.chatFinalOnly {
		delete(input, "available_skills")
		delete(input, "application_info")
		skills := workflowRecords(input["active_skills"])
		for i, skill := range skills {
			skills[i] = pick(skill, "id", "name", "description", "version", "status")
		}
		input["active_skills"] = skills
		observations := []M{}
		var rejected M
		for _, row := range workflowRecords(input["observations"]) {
			if row["status"] == "invalid_call" {
				rejected = pick(row, "tool_id", "status", "error")
				continue
			}
			observations = append(observations, pick(row, "tool_id", "status", "run_id", "result", "error", "errors", "artifact", "timezone", "calendar_dates"))
		}
		if rejected != nil {
			observations = append(observations, rejected)
		}
		input["observations"] = observations
	} else {
		system += "\n" + chatContextWindowInstruction + "\n" + chatConversationMemoryInstruction
		if len(chatKnowledgeSourceCoverage(workflowRecords(input["observations"]))) > 0 {
			system += "\n" + chatSourceCoverageInstruction
		}
	}
	var schema json.RawMessage
	if call.Schema != "" {
		schema = generationSchema(call.Schema, input)
		if !openAIStrictHost(cfg) {
			// Count the actual grammar alternatives, not just the source schema.
			schema = grammarPropertyOrder(ollamaGrammarSchema(schema))
		}
	}
	ratio := 0.0
	if value, ok := q.server.llmTokenRatios.Load(llmBudgetKey(cfg)); ok {
		ratio = value.(float64)
	}
	target := sharedLLMContext(cfg)
	source, known := "runner_configuration", true
	if !builtinLLMProvider(str(cfg, "provider")) {
		// The server's own window comes first. A refusal inside it and a
		// number set for the connection are tighter facts and win.
		key, override, configured := llmBudgetKey(cfg), int(num(cfg, "chat_context_tokens")), int(num(cfg, "server_context_length"))
		if override > 0 {
			target, source, known = override, "provider_refusal", false
		} else if configured >= 4096 {
			target, source, known = configured, "connection_setting", true
		}
		if cached, ok := q.server.llmChatBudgets.Load(key); ok && override <= 0 {
			state := cached.(M)
			switch {
			case configured < 4096:
				target, source, known = int(num(state, "budget")), str(state, "source"), boolean(state, "known")
			case str(state, "source") == "provider_refusal" && int(num(state, "budget")) < target:
				target, source, known = int(num(state, "budget")), str(state, "source"), false
			}
		}
		if source == "runner_configuration" && !call.chatFinalOnly {
			// Unknown is not a 16K server limit: the window follows the input,
			// but not past a sane ceiling. Optional material is packed to the
			// ceiling, so the server is not asked to refuse first.
			estimated := chatInputTokens(input, system, schema, ratio)
			target = min(llmUnknownWindowCeiling, max(target, estimated+max(512, estimated/7)+1024))
			source, known = "server_window_unknown", false
		} else if source == "runner_configuration" {
			source, known = "final_answer_window", false
		}
	}
	reserve := outputTokens
	if reserve <= 0 {
		reserve = max(512, target/8)
	}
	// The response schema goes to the server as a parameter of the request and
	// is not part of the prompt it tokenizes, so it is not counted in it. The
	// window is priced by the exact counts the server gave for this model and
	// decision type; until it gave none, by the estimate as before.
	fit := llmTokenFit{ratio: 1, margin: 1, scope: "none"}
	if !builtinLLMProvider(str(cfg, "provider")) {
		fit = q.server.llmTokenFit(llmBudgetKey(cfg), chatRequestID(q), llmDecisionType(string(call.Purpose), call.Schema))
	}
	promptTokens := chatInputTokens(input, system, nil, ratio)
	schemaTokens := max(0, chatInputTokens(input, system, schema, ratio)-promptTokens)
	fitTokens := int(float64(max(0, target-reserve))*fit.ratio/fit.margin) + schemaTokens
	packed, err := packChatInputWithTools(input, system, schema, target, reserve, fitTokens, ratio, call.nativeChatTools)
	if err != nil {
		return nil, system, err
	}
	window := obj(packed, "context_window")
	window["budget_source"], window["server_limit_known"] = source, known
	window["calibration"] = M{"ratio": fit.ratio, "margin": fit.margin, "samples": fit.samples, "scope": fit.scope}
	window["input_tokens_predicted"] = int(math.Ceil(float64(max(0, int(num(window, "input_tokens_estimated"))-schemaTokens)) / fit.ratio))
	q.chatRecordOfferedTools(str(row, "id"), packed)
	return packed, system, nil
}

func (q *request) chatRecordContext(call AnalysisRequest, user any) {
	input := obj(M{"input": user}, "input")
	if q.workflowRun == nil || q.workflowRun["object_type"] != "chat" {
		return
	}
	if !call.scopedAgent && validUUID(str(q.workflowRun, "object_id")) {
		q.chatRecordEditorContext(q.workflowRun["object_id"], input)
	}
	if len(obj(input, "context_window")) == 0 {
		return
	}
	ranges := []M{}
	if call.nativeChatTools || call.Schema == "ChatToolStart" || call.Schema == "ChatToolDecision" || call.Schema == "ChatStepPlan" || call.Schema == "ChatStepFinal" || call.Schema == "ChatDeliveryCheck" {
		ranges = chatDeliveredRanges(input)
	}
	details := copyMap(obj(input, "context_window"))
	q.chatRecordSourceRanges(q.workflowRun["object_id"], ranges)
	details["source_ranges_count"] = len(ranges)
	details["purpose"] = string(call.Purpose)
	q.chatActivity(q.workflowRun["object_id"], "context-window:"+hash(details), "context_window", "Контекст модели собран", details)
}
