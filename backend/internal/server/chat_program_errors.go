package server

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
			failures = append(failures, M{"tool_id": id, "status": entry["status"], "messages": messages, "artifact": entry["artifact"]})
		}
	}
	entry := obj(details, "entry")
	add(str(details, "tool_id"), entry)
	// Other failures in the same parallel group are useful repair feedback too.
	for _, call := range workflowRecords(p["queue"]) {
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
