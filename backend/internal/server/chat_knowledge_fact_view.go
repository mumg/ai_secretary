package server

import "strings"

const chatFacetValueSetInstruction = "В сводке сохраняй разные конкретные значения свойств из всех карточек. Перечисленные версии не заменяй диапазонами; если у родителя указан диапазон, отдельно сохрани подтверждённые версии его частей."

func knowledgeObjectsNextPage(args, result M) M {
	next, present := result["next_offset"]
	if !present || next == nil {
		return nil
	}
	arguments := workflowClone(args)
	arguments["offset"] = next
	return M{"tool_id": "core.knowledge.objects", "arguments": arguments}
}

// Facet content is the evidence requested by the caller. Keep every card and
// its coverage flags; large hierarchy/document metadata remains addressable in
// the immutable original result instead of crowding out the actual facts.
func chatKnowledgeFacetObservation(row M) M {
	args := obj(row, "arguments")
	if row["tool_id"] != "core.knowledge.objects" || row["status"] != "COMPLETED" || strings.TrimSpace(str(args, "aspect")) == "" || str(row, "run_id") == "" {
		return row
	}
	result := obj(row, "result")
	if boolean(result, "metadata_indexed") && obj(obj(result, "metadata_reader"), "arguments")["run_id"] == row["run_id"] {
		return row
	}
	items := workflowRecords(result["items"])
	for i, item := range items {
		view := pick(item, "id", "name", "level", "level_id", "space", "cards")
		items[i] = view
	}
	result["items"], result["metadata_indexed"] = items, true
	result["metadata_reader"] = M{"tool_id": "core.execution.result", "arguments": M{"run_id": row["run_id"]}}
	result["next_page"] = knowledgeObjectsNextPage(args, result)
	result["source_page"] = M{"kind": "records", "offset": num(args, "offset"), "next_offset": result["next_offset"], "total": result["total"]}
	result["instruction"] = str(result, "instruction") + " Тексты выбранного аспекта и признаки их полноты сохранены в items[].cards. next_page продолжает перечень объектов. metadata_reader читает метаданные JSON только этой страницы, а не следующие объекты; не перечитывай JSON ради уже видимых текстов карточек. " + chatFacetValueSetInstruction
	row["result"] = result
	return row
}

// Full card bodies need no per-card paging envelope in the model window. The
// immutable result still owns that metadata; partial cards retain it verbatim.
func chatCompactKnowledgeFacetCards(row M) bool {
	if row["tool_id"] != "core.knowledge.objects" || row["status"] != "COMPLETED" || str(row, "run_id") == "" || str(obj(row, "arguments"), "aspect") == "" {
		return false
	}
	row = chatKnowledgeFacetObservation(row)
	result := obj(row, "result")
	if boolean(result, "fact_metadata_compacted") {
		return false
	}
	items := workflowRecords(result["items"])
	changed := false
	visible := []M{}
	withoutCards := []string{}
	for _, item := range items {
		if len(workflowRecords(item["cards"])) == 0 && str(item, "id") != "" {
			withoutCards = append(withoutCards, str(item, "id"))
			changed = true
			continue
		}
		visible = append(visible, item)
		for _, key := range []string{"level", "level_id", "space"} {
			if _, present := item[key]; present {
				delete(item, key)
				changed = true
			}
		}
		cards := workflowRecords(item["cards"])
		complete := M{}
		remaining := []M{}
		for _, card := range cards {
			key, text := str(card, "key"), str(card, "text")
			if key != "" && text != "" && card["truncated"] == false && num(card, "offset") == 0 && card["next_offset"] == nil && complete[key] == nil {
				complete[key] = text
			} else {
				remaining = append(remaining, card)
			}
		}
		if len(complete) == 0 {
			continue
		}
		item["complete_cards"] = complete
		if len(remaining) > 0 {
			item["cards"] = remaining
		} else {
			delete(item, "cards")
			delete(item, "name")
		}
		changed = true
	}
	if changed {
		for _, key := range []string{"artifact", "execution", "name"} {
			delete(row, key)
		}
		delete(result, "levels")
		result["items"] = visible
		result["metadata_reader"] = M{"tool_id": "core.execution.result", "arguments": M{"run_id": row["run_id"]}}
		result["metadata_indexed"] = true
		result["objects_without_cards"] = withoutCards
		result["fact_metadata_compacted"] = true
		result["instruction"] = str(result, "instruction") + " complete_cards — словарь ключ карточки → полный исходный текст (truncated=false, offset=0, next_offset=null). Это видимые полные факты, а не индекс. Остальные cards сохраняют исходные признаки и продолжения. objects_without_cards — ID объектов этой страницы без карточек выбранного аспекта. Исходные названия, уровни и метаданные карточек доступны через metadata_reader."
	}
	return changed
}

func chatIndexFacetInstructions(input M, rows []M) bool {
	counts := map[string]int{}
	for _, row := range rows {
		if row["tool_id"] == "core.knowledge.objects" && boolean(obj(row, "result"), "fact_metadata_compacted") {
			counts[str(obj(row, "result"), "instruction")]++
		}
	}
	instructions := obj(input, "result_instructions")
	if instructions == nil {
		instructions = M{}
	}
	changed := false
	for _, row := range rows {
		result := obj(row, "result")
		text := str(result, "instruction")
		if row["tool_id"] != "core.knowledge.objects" || !boolean(result, "fact_metadata_compacted") || text == "" || counts[text] < 2 {
			continue
		}
		id := ""
		for key, value := range instructions {
			if value == text {
				id = key
				break
			}
		}
		if id == "" {
			id = "facet_" + hash(text)[:12]
			instructions[id] = text
		}
		result["instruction_ref"] = id
		delete(result, "instruction")
		changed = true
	}
	if changed {
		input["result_instructions"] = instructions
	}
	return changed
}

func chatHasFacetEvidence(observations []M) bool {
	for _, row := range observations {
		if row["tool_id"] == "core.knowledge.objects" && row["status"] == "COMPLETED" && str(obj(row, "arguments"), "aspect") != "" {
			return true
		}
	}
	return false
}

// Execution-result pages repeat an immutable facet result whose exact selected
// texts are already visible. Keep their ranges and readers, not a second JSON
// copy. A fresh direct preparation remains visible for explicit metadata reads.
func chatIndexFacetReadbacks(input M, rows []M) {
	visible := stringSet{}
	for _, row := range rows {
		result := obj(row, "result")
		if row["tool_id"] == "core.knowledge.objects" && row["status"] == "COMPLETED" && boolean(result, "fact_metadata_compacted") && !boolean(row, "context_compacted") {
			visible[str(row, "run_id")] = true
		}
	}
	latest := -1
	for i, row := range rows {
		if row["tool_id"] == "core.execution.result" && row["status"] == "COMPLETED" && visible[str(obj(row, "arguments"), "run_id")] {
			latest = i
		}
	}
	for i, row := range rows {
		source := str(obj(row, "arguments"), "run_id")
		if i == latest || row["tool_id"] != "core.execution.result" || row["status"] != "COMPLETED" || boolean(row, "context_compacted") || source == "" || !visible[source] {
			continue
		}
		index := chatResultControlFacts(obj(row, "result"))
		index["stored"], index["reader"], index["run_id"] = true, "core.execution.result", source
		index["source_facts_run_id"] = source
		index["content_included"] = false
		row["result"], row["context_compacted"] = index, true
	}
	preparation := workflowRecords(input["context_preparation"])
	for i := 1; i < len(preparation); i++ {
		row := preparation[i]
		if row["tool_id"] == "core.execution.result" && row["status"] == "COMPLETED" && !boolean(row, "context_compacted") && visible[str(obj(row, "arguments"), "run_id")] {
			row["result"] = chatPreparationContextIndex(row)
			row["context_compacted"] = true
		}
	}
	if len(preparation) > 0 {
		input["context_preparation"] = preparation
	}
}
