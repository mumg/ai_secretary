package server

// Tool results reach the next step decision as data: the model executes the
// plan and needs the factual results, bounded by the context window. A large
// window shows a fresh result whole, up to a quarter of the window and never
// more than this many estimated tokens: the allowance used to grow with the
// window alone, 55 thousand tokens for one result at a 221 thousand window.
const chatObservationResultLimit = 32768

// The latest calls keep their arguments: the model corrects its last calls
// from them. An older call keeps its outcome only. The arguments are the
// model's own text and came back in every decision (56 thousand characters of
// slide replacements in one request of the installed application).
const (
	chatObservationArgumentTurns   = 12
	chatObservationRejectionTurns  = 6
	chatObservationArgumentMinimum = 1200
)

func chatModelObservations(rows []M, window ...int) []M {
	limit := 4096
	if len(window) > 0 && window[0] > 0 {
		limit = max(2048, min(window[0]/4, chatObservationResultLimit))
	}
	versions := map[string]float64{}
	for _, row := range rows {
		if row["status"] == "COMPLETED" {
			ref := obj(obj(row, "result"), "context_ref")
			if id := str(ref, "id"); validUUID(id) && num(ref, "revision") > versions[id] {
				versions[id] = num(ref, "revision")
			}
		}
		if row["status"] == "COMPLETED" && (row["tool_id"] == "core.chat_context.save" || row["tool_id"] == "core.chat_context.patch" || row["tool_id"] == "core.chat_context.read") {
			result := obj(row, "result")
			if id := str(result, "id"); id != "" && num(result, "revision") > versions[id] {
				versions[id] = num(result, "revision")
			}
		}
	}
	// Retain recent rejected arguments and the newest confirmed small writes,
	// sharing one token allowance.
	// A reference alone must not leave an older full read looking authoritative.
	retained, seen, remaining := map[int]bool{}, map[string]bool{}, limit
	for i := len(rows) - 1; i >= 0; i-- {
		row, result := rows[i], obj(rows[i], "result")
		if row["status"] != "COMPLETED" && (row["tool_id"] == "core.chat_context.save" || row["tool_id"] == "core.chat_context.patch") && i >= len(rows)-40 {
			if tokens := llmTokenSize(row["arguments"]); tokens <= remaining {
				retained[i], remaining = true, remaining-tokens
			}
			continue
		}
		id := str(result, "id")
		if row["tool_id"] != "core.chat_context.save" || row["status"] != "COMPLETED" || id == "" || seen[id] {
			continue
		}
		if num(result, "revision") != versions[id] {
			continue
		}
		seen[id] = true
		if value, exists := obj(row, "arguments")["value"]; exists {
			if tokens := llmTokenSize(value) + llmTokenSize(result["applied_changes"]); tokens <= remaining {
				retained[i], remaining = true, remaining-tokens
			}
		}
	}
	oversized := func(value any) bool {
		// Bytes bound tokens from above, so most results skip tokenization.
		return len(workflowJSON(value)) > limit && llmTokenSize(value) > limit
	}
	// A tool search lists each tool once across every search of the request.
	listedTools := stringSet{}
	out := []M{}
	for i, row := range rows {
		v := workflowClone(row)
		chatCompactObservationArguments(v, row, i, len(rows))
		ref := obj(obj(v, "result"), "context_ref")
		if current := versions[str(ref, "id")]; current > num(ref, "revision") {
			ref["stale"], ref["current_revision"] = true, current
		}
		if row["tool_id"] == "core.knowledge.objects" && str(obj(row, "arguments"), "aspect") != "" {
			// Facet pages are bounded source records, like memory search. Keep
			// their requested facts in executor inputs too; a generic per-result
			// digest would erase them before the total context budget is fitted.
			out = append(out, chatKnowledgeFacetObservation(v))
			continue
		}
		if row["tool_id"] == "core.chat_context.save" || row["tool_id"] == "core.chat_context.patch" {
			args := obj(v, "arguments")
			result := obj(v, "result")
			confirmed := row["status"] == "COMPLETED" && str(result, "id") != "" && num(result, "revision") > 0
			if !confirmed && retained[i] {
				out = append(out, v)
				continue
			}
			if confirmed && retained[i] {
				v["saved_state"] = M{"id": obj(row, "result")["id"], "revision": obj(row, "result")["revision"], "path": args["path"], "value": args["value"]}
				if changes := obj(obj(row, "result"), "applied_changes"); len(changes) > 0 {
					obj(v, "saved_state")["applied_changes"] = changes
					delete(obj(v, "result"), "applied_changes")
				}
			}
			if num(obj(row, "result"), "revision") < versions[str(obj(row, "result"), "id")] {
				delete(obj(v, "result"), "applied_changes")
				obj(v, "result")["stale"] = true
				obj(v, "result")["current_revision"] = versions[str(obj(row, "result"), "id")]
			}
			delete(args, "value")
			if row["tool_id"] == "core.chat_context.patch" {
				operations := []M{}
				for _, operation := range workflowRecords(args["operations"]) {
					operations = append(operations, pick(operation, "op", "path", "from"))
				}
				args["operations"] = operations
			}
			if confirmed {
				args["stored_in_context"] = pick(result, "id", "revision")
			} else if _, value := obj(row, "arguments")["value"]; value || row["tool_id"] == "core.chat_context.patch" && len(workflowRecords(obj(row, "arguments")["operations"])) > 0 {
				v["arguments_omitted"] = true
			}
			out = append(out, v)
			continue
		}
		if row["tool_id"] == "core.chat_context.read" {
			result := obj(v, "result")
			if revision := versions[str(result, "id")]; revision > num(result, "revision") {
				delete(result, "value")
				result["stale"], result["current_revision"] = true, revision
				result["instruction"] = "Это чтение старше подтверждённого изменения. Актуальная сохранённая часть показана в saved_state; для других частей прочитай текущую revision через core.chat_context.read."
			} else if i < len(rows)-40 {
				delete(obj(v, "result"), "value")
				obj(v, "result")["instruction"] = "Прочитанная часть сохранена в рабочем контексте; повторно читай только при необходимости. Плагину передавай context_id/context_revision."
			}
			out = append(out, v)
			continue
		}
		// The bounded skill inventory is the path-to-file_id map required by
		// plugin calls. Hiding it makes rereading asset catalogs unproductive.
		if row["tool_id"] == "core.skills.read" || row["tool_id"] == "core.memory.search" {
			out = append(out, v)
			continue
		}
		if row["tool_id"] == "core.tools.search" {
			// The receipt of a native call is that call's own result in the
			// provider's conversation: it lists what the call found.
			if len(obj(row, "native_call")) == 0 {
				v["result"] = chatToolSearchIndex(row, listedTools)
			} else {
				result := obj(row, "result")
				v["result"] = pick(result, "mode", "total", "truncated", "instruction")
				obj(v, "result")["items"] = toolCatalogSummary(workflowRecords(result["items"]))
			}
			out = append(out, v)
			continue
		}
		if row["tool_id"] == "core.execution.result" || row["tool_id"] == "core.skills.read_file" || row["tool_id"] == "core.files.read_text" || row["tool_id"] == "core.memory.read" || row["tool_id"] == "core.knowledge.read" || row["tool_id"] == "core.chat_context.read_message" {
			// Pages are already bounded by the tool contract (in Unicode characters).
			// Applying the ordinary byte budget again hides the page and its cursor.
			if i < len(rows)-40 {
				v["result"] = pick(obj(row, "result"), "id", "path", "text_available", "total", "offset", "next_offset")
				obj(v, "result")["instruction"] = "Текст старой страницы скрыт. При необходимости повторно прочитай исходный run_id с offset и limit из arguments, а не результат чтения."
				if row["tool_id"] == "core.skills.read_file" || row["tool_id"] == "core.files.read_text" {
					obj(v, "result")["instruction"] = "Текст старой страницы ресурса скрыт. Продолжай с next_offset; при необходимости повторно прочитай исходный file_id с offset и limit из arguments через core.skills.read_file."
					if row["tool_id"] == "core.files.read_text" {
						obj(v, "result")["instruction"] = "Текст старой страницы файла скрыт. Продолжай с next_offset; при необходимости прочитай исходный file_id с offset и limit через core.files.read_text."
					}
				}
				if row["tool_id"] == "core.knowledge.read" {
					v["result"] = pick(obj(row, "result"), "id", "version", "offset", "next_offset", "source_truncated", "source_warning")
					obj(v, "result")["instruction"] = "Прочитай материал заново через core.knowledge.read с исходными id/version или продолжи с next_offset."
				}
				if row["tool_id"] == "core.memory.read" {
					v["result"] = pick(obj(row, "result"), "id", "revision", "card_key", "object_id", "offset", "end_offset", "total", "next_offset", "text_complete", "source_truncated", "query", "match_found")
					obj(v, "result")["instruction"] = "Текст старой страницы памяти скрыт. Для продолжения используй исходный id записи и next_offset через core.memory.read."
				}
				if row["tool_id"] == "core.chat_context.read_message" {
					v["result"] = pick(obj(row, "result"), "request_id", "field", "sha256", "offset", "next_offset", "total_chars", "has_more")
					obj(v, "result")["instruction"] = "Текст старой страницы сообщения скрыт. При необходимости перечитай его через core.chat_context.read_message с request_id, field и offset."
				}
			}
			out = append(out, v)
			continue
		}
		if i < len(rows)-40 || oversized(v["result"]) {
			if row["tool_id"] == "core.chat_context.list" && row["status"] == "COMPLETED" {
				result := obj(v, "result")
				items := []M{}
				for _, item := range workflowRecords(result["items"]) {
					ref := pick(item, "id", "revision", "title", "kind")
					ref["overview"] = pick(obj(item, "overview"), "primary_collection", "pages_count")
					items = append(items, ref)
				}
				v["result"] = M{"items": items, "next_offset": result["next_offset"], "instruction": "Список содержит ID и ревизии записей. Для инструмента с context_id и context_revision используй эту пару из одной записи. Для содержимого записи используй core.chat_context.read."}
				out = append(out, v)
				continue
			}
			result := chatResultControlFacts(obj(v, "result"))
			result["stored_result_run_id"], result["digest"] = row["run_id"], chatObservationDigest(row["result"])
			result["instruction"] = "Большой результат сохранён. context_ref содержит фактическую сохранённую ревизию после подстроек; используй её для следующих вызовов. Счётчики и ok — фактический итог, digest — размеры и структура. Для деталей начни с core.execution.result с исходным run_id и query; не читай все страницы подряд без необходимости."
			v["result"] = result
		}
		out = append(out, v)
	}
	return out
}

// chatToolSearchIndex is what a decision needs from a tool search: the tools
// it found that no earlier search of the request had listed. Their contracts
// are in tools; their summaries used to be repeated by every search in every
// decision. The body-level deduplication does not see identical lists behind
// different queries. In the installed application one search returned the
// whole catalog of 94 tools, and four searches stacked four such lists.
func chatToolSearchIndex(row M, listed stringSet) M {
	result := obj(row, "result")
	index := pick(result, "mode", "total", "truncated", "instruction")
	found, repeated := []string{}, 0
	for _, tool := range workflowRecords(result["items"]) {
		id := str(tool, "id")
		if id == "" || listed[id] {
			repeated++
			continue
		}
		listed[id] = true
		found = append(found, id)
	}
	index["found"], index["already_listed"] = found, repeated
	// A search without matches keeps its own explanation.
	if index["instruction"] == nil {
		index["instruction"] = "Найденные функции перечислены по id, их полные контракты уже переданы в tools. Вызывай нужную функцию по точному id из tools. already_listed — сколько найденных уже перечислено в более ранних поисках."
	}
	return index
}

// chatCompactObservationArguments leaves out the arguments of a call the model
// does not need to see any more: a rejected call outside the latest rejections,
// or a completed call outside the latest calls, when they are large. The
// identifiers of the call stay, so the result can still be told apart.
func chatCompactObservationArguments(view, row M, index, total int) {
	args := obj(row, "arguments")
	if len(args) == 0 || index >= total-chatObservationArgumentTurns {
		return
	}
	if row["status"] != "COMPLETED" && index >= total-chatObservationRejectionTurns {
		return
	}
	if len(workflowJSON(args)) <= chatObservationArgumentMinimum {
		return
	}
	summary := pick(args, "resource_id", "context_id", "id", "revision", "context_revision", "draft_revision", "slide_revision", "slide_number", "run_id", "file_id", "skill_id", "card_key", "request_id", "field", "query")
	summary["arguments_omitted"] = true
	view["arguments"] = summary
}

// These bounded control values must survive either result-size or total-window
// compaction. Losing a committed revision makes an old source look current.
func chatResultControlFacts(result M) M {
	control := M{}
	for _, key := range []string{"id", "revision", "resource_id", "slide_number", "slide_revision", "draft_revision", "score", "inspection_required", "ok", "status", "state", "total_errors", "total_warnings", "slides_count", "total", "offset", "next_offset", "has_more"} {
		switch value := result[key].(type) {
		case string:
			control[key] = bounded(value, 160)
		case bool, int, int64, float64:
			control[key] = value
		case nil:
			if _, present := result[key]; present {
				control[key] = nil
			}
		}
	}
	if next := obj(result, "next_page"); next["tool_id"] == "core.knowledge.objects" {
		control["next_page"] = workflowClone(next)
	}
	if link := str(result, "download_url"); link != "" {
		control["download_url"] = link
		if filename := str(result, "filename"); filename != "" {
			control["filename"] = bounded(filename, 240)
		}
	}
	if ref := obj(result, "context_ref"); validUUID(str(ref, "id")) && num(ref, "revision") > 0 {
		control["context_ref"] = pick(ref, "id", "revision", "previous_revision", "stale", "current_revision")
	}
	return control
}
