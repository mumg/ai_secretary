package server

const chatRejectedReadBatchProblem = "Проверка текущего шага не пройдена, а весь батч повторяет уже успешно выполненные чтения с теми же аргументами. Эти результаты уже находятся в observations; повторный запуск не добавит недостающих сведений. Разбери batch_verification.checks и контракт tools: выбери чтение нужного содержимого или измени параметры. Для памяти и рабочего контекста доступен action=prepare_context. Не повторяй этот батч и не выдавай перечень объектов за их свойства."

// A failed achievement check is not a failure to execute the preceding reads.
// Reject a wholly unchanged retry before dispatch; corrections, pagination and
// scoped context rereads remain available. A later effect may invalidate a read.
func chatRejectedReadBatchReplay(decision, agent M, catalog []M) string {
	review := obj(agent, "batch_verification")
	if review["verified"] != false || review["execution_step_id"] != decision["execution_step_id"] {
		return ""
	}
	calls := workflowRecords(decision["calls"])
	if len(calls) == 0 {
		return ""
	}
	observations := workflowRecords(agent["observations"])
	for _, call := range calls {
		id := str(call, "tool_id")
		tool := chatCatalogTool(catalog, id)
		if tool == nil || !boolean(tool, "idempotent") || chatStepEffects(tool, obj(call, "arguments")) || chatPlannerContextRead(id) {
			return ""
		}
		found := false
		for i := len(observations) - 1; i >= 0; i-- {
			prior := observations[i]
			priorTool := chatCatalogTool(catalog, str(prior, "tool_id"))
			if str(prior, "tool_id") != "" && prior["status"] != "invalid_call" && (priorTool == nil || chatStepEffects(priorTool, obj(prior, "arguments"))) {
				return "" // The source may have changed after the earlier read.
			}
			if prior["tool_id"] != id || hash(prior["arguments"]) != hash(call["arguments"]) || prior["status"] == "invalid_call" {
				continue
			}
			found = prior["status"] == "COMPLETED" && validUUID(str(prior, "run_id"))
			break
		}
		if !found {
			return ""
		}
	}
	return chatRejectedReadBatchProblem
}
