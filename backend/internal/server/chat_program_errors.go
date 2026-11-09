package server

// A rejected repair never replaces the executed plan, but it is the previous
// answer for the next repair. Pair its diagnostic with that exact candidate.
func chatProgramCorrectionInput(input, p, agent M) M {
	result := workflowClone(input)
	plan := obj(p, "plan")
	result["pipeline_phase"] = "correction"
	result["program_artifacts"] = agent["program_artifacts"]
	result["program_error"] = chatProgramCorrectionError(p)
	result["ledger"] = chatProgramLedgerSummary(obj(p, "ledger"))
	result["previous_program"] = chatProgramRepairResponse(plan)
	result["previous_program_source"] = p["source_artifact"]
	feedback := workflowClone(obj(agent, "decision_error"))
	if previous := obj(feedback, "previous_response"); len(previous) > 0 {
		result["previous_program"] = chatProgramRepairResponse(previous)
		result["previous_program_source"] = feedback["source_artifact"]
		result["executed_program"] = pick(plan, "execution_step_id", "declarations")
		result["executed_program_source"] = p["source_artifact"]
		result["program_error"] = pick(feedback, "class", "message", "source_artifact")
		delete(feedback, "previous_response")
		feedback["previous_response_location"] = "previous_program"
		feedback["instruction"] = "Исправь последний отклонённый ответ из previous_program по program_error. Это предыдущая попытка коррекции; она не исполнялась. executed_program и ledger описывают ранее исполнявшуюся программу и фактические действия. Не возвращай её старые исходники вместо исправления последней попытки."
	}
	result["decision_error"] = feedback
	return result
}

// Tool diagnostics are control feedback, not a preview of a document body.
// Keep the actionable tail (paths, bounds and repair hints) out of the generic
// 160-character observation digest. Bodies and arguments stay behind pointers.
func chatProgramCorrectionError(p M) M {
	error := obj(p, "error")
	out := pick(error, "class", "pc")
	out["message"] = bounded(str(error, "message"), 2000)
	details := obj(error, "details")
	out["tool_id"] = details["tool_id"]
	failures := []M{}
	remaining := 6000
	add := func(id string, entry M) {
		if len(failures) >= 6 || remaining <= 0 {
			return
		}
		messages := []string{}
		var collect func(any)
		collect = func(value any) {
			if remaining <= 0 || len(messages) >= 6 {
				return
			}
			switch v := value.(type) {
			case string:
				if v != "" {
					text := bounded(v, min(2000, remaining))
					messages = append(messages, text)
					remaining -= len(text)
				}
			case M:
				for _, key := range []string{"message", "error", "errors"} {
					collect(v[key])
				}
			case map[string]any:
				collect(M(v))
			case []M:
				for _, item := range v {
					collect(item)
				}
			case []any:
				for _, item := range v {
					collect(item)
				}
			}
		}
		collect(entry["error"])
		if len(messages) > 0 {
			failure := M{"tool_id": id, "status": entry["status"], "messages": messages, "artifact": entry["artifact"]}
			args := obj(entry, "arguments")
			if validUUID(str(args, "context_id")) && num(args, "context_revision") > 0 {
				failure["input_context"] = M{"id": args["context_id"], "revision": args["context_revision"]}
			}
			failures = append(failures, failure)
		}
	}
	entry := obj(details, "entry")
	add(str(details, "tool_id"), entry)
	// Other failures in the same parallel group are useful repair feedback too.
	for _, call := range workflowRecords(p["queue"]) {
		if str(error, "class") != "tool" {
			break
		}
		if call["key"] == details["fingerprint"] {
			continue
		}
		candidate := obj(obj(p, "ledger"), str(call, "key"))
		if candidate["status"] != "COMPLETED" && candidate["status"] != "STARTED" {
			add(str(call, "tool_id"), candidate)
		}
	}
	out["tool_failures"] = failures
	out["instruction"] = "Исправь причину по полным messages и актуальному контракту tools. Пути и рекомендуемые границы — диагностика инструмента. Не требуй от пользователя исправлять макет или писать код. Сохрани исходное поручение, готовые данные и успешные вызовы; для подробностей используй artifact."
	return out
}
