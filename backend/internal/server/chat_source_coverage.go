package server

import "sort"

const chatSourceCoverageInstruction = `source_coverage вычислен ядром по завершённым вызовам исходного инструмента: цепочка от offset=0, точное число записей каждой страницы, неизменный total, непрерывные next_offset и конечный null. Это структурное доказательство обхода, а не вердикт другой модели. complete=true подтверждает полный обход перечня с указанными filters; не объявляй его непрочитанным из-за ненулевых курсоров ранних страниц или символьных курсоров core.execution.result/context_preparation. Содержимое и версии сверяй по видимым первичным карточкам: индекс обхода не заменяет скрытые тексты и не отменяет partial_cards_at_listing или последующее полное чтение карточки. complete=false не подтверждает полный перечень.`

type chatCoveragePage struct {
	offset, count, total, cards, partial int
	next                                 *int
	run                                  string
	ids                                  []string
	valid                                bool
}
type chatCoverageGroup struct {
	filters M
	pages   map[int]chatCoveragePage
}

func chatCoverageNumber(value any) (int, bool) {
	switch n := value.(type) {
	case int:
		return n, n >= 0 && int64(n) <= 2147483647
	case float64:
		if n >= 0 && n <= 2147483647 && float64(int(n)) == n {
			return int(n), true
		}
	}
	return 0, false
}

// The model checks meaning; record-page traversal is a deterministic invariant.
// Only completed immutable source results participate, never JSON readbacks.
func chatKnowledgeSourceCoverage(rows []M) []M {
	groups := map[string]*chatCoverageGroup{}
	order := []string{}
	for _, row := range rows {
		if row["tool_id"] != "core.knowledge.objects" || row["status"] != "COMPLETED" || str(row, "run_id") == "" {
			continue
		}
		args, result := obj(row, "arguments"), obj(row, "result")
		filters := workflowClone(args)
		delete(filters, "offset")
		for _, key := range []string{"query", "within", "level", "aspect", "space"} {
			if value, ok := filters[key].(string); ok && value == "" {
				delete(filters, key)
			}
		}
		key := hash(M{"filters": filters, "request_id": obj(row, "execution")["request_id"]})
		if groups[key] == nil {
			groups[key] = &chatCoverageGroup{filters: filters, pages: map[int]chatCoveragePage{}}
			order = append(order, key)
		}
		offset, offsetOK := 0, true
		if value, present := args["offset"]; present {
			offset, offsetOK = chatCoverageNumber(value)
		}
		total, totalOK := chatCoverageNumber(result["total"])
		items := workflowRecords(result["items"])
		count := len(items) + len(stringsArray(result["objects_without_cards"]))
		_, knownItems := result["items"]
		knownItems = knownItems && result["items"] != nil && !boolean(row, "context_compacted")
		nextValue, hasNext := result["next_offset"]
		if !hasNext && boolean(obj(result, "source_page"), "collection_complete") && boolean(result, "fact_metadata_compacted") {
			nextValue, hasNext = obj(result, "source_page")["next_offset_at_read"]
		}
		page := chatCoveragePage{offset: offset, count: count, total: total, run: str(row, "run_id"), valid: offsetOK && totalOK && knownItems && hasNext}
		page.ids = append(page.ids, stringsArray(result["objects_without_cards"])...)
		if next := nextValue; next != nil {
			n, ok := chatCoverageNumber(next)
			page.next, page.valid = &n, page.valid && ok
		}
		for _, item := range items {
			page.ids = append(page.ids, str(item, "id"))
			page.cards += len(obj(item, "complete_cards"))
			for _, card := range workflowRecords(item["cards"]) {
				page.cards++
				if card["truncated"] != false || num(card, "offset") != 0 || card["next_offset"] != nil || str(card, "text") == "" {
					page.partial++
				}
			}
		}
		if !offsetOK {
			page.offset = -1
		}
		groups[key].pages[page.offset] = page // latest read of the same source offset
	}
	out := []M{}
	for _, key := range order {
		group := groups[key]
		entry := M{"tool_id": "core.knowledge.objects", "kind": "records", "filters": group.filters, "complete": false}
		chain, visited := []M{}, map[int]bool{}
		objectsSeen := stringSet{}
		cursor, total, objects, cards, partial := 0, -1, 0, 0, 0
		for {
			page, found := group.pages[cursor]
			if !found || !page.valid || visited[cursor] {
				entry["missing_or_invalid_offset"] = cursor
				break
			}
			if total < 0 {
				total = page.total
			}
			if page.total != total || int64(page.offset)+int64(page.count) > int64(total) {
				entry["problem"] = "inconsistent_total_or_count"
				break
			}
			unique := true
			for _, id := range page.ids {
				if id == "" || objectsSeen[id] {
					unique = false
				}
				objectsSeen[id] = true
			}
			if !unique {
				entry["problem"] = "duplicate_or_missing_object_id"
				break
			}
			visited[cursor] = true
			var next any
			if page.next != nil {
				next = *page.next
			}
			chain = append(chain, M{"offset": cursor, "count": page.count, "next_offset": next, "run_id": page.run})
			objects, cards, partial = objects+page.count, cards+page.cards, partial+page.partial
			if page.next == nil {
				entry["complete"] = page.offset+page.count == total
				break
			}
			if *page.next <= cursor || *page.next != page.offset+page.count {
				entry["problem"] = "non_contiguous_next_offset"
				break
			}
			cursor = *page.next
		}
		entry["chain"], entry["total"], entry["listed_objects"] = chain, total, objects
		entry["listed_cards"], entry["partial_cards_at_listing"] = cards, partial
		if entry["complete"] != true {
			offsets := []int{}
			for offset := range group.pages {
				offsets = append(offsets, offset)
			}
			sort.Ints(offsets)
			entry["available_offsets"] = offsets
		}
		out = append(out, entry)
	}
	return out
}

// Historical next-page actions are not outstanding work once the entire source
// chain is closed. Present these pages as evidence of the completed collection;
// the immutable reader and source_coverage retain their original provenance.
// Card-level cursors and truncation flags remain untouched.
func chatClosedSourcePageView(input M) {
	if str(input, "pipeline_phase") != "assessment" && !boolean(input, "completion_review") && !boolean(input, "batch_achievement_review") {
		return
	}
	closed := map[string]M{}
	for i, coverage := range workflowRecords(input["source_coverage"]) {
		if !boolean(coverage, "complete") {
			continue
		}
		for _, page := range workflowRecords(coverage["chain"]) {
			closed[str(page, "run_id")] = M{"offset": page["offset"], "count": page["count"], "next_offset_at_read": page["next_offset"], "total": coverage["total"], "collection_complete": true, "coverage_index": i}
		}
	}
	rows := workflowRecords(input["observations"])
	for _, row := range rows {
		page := closed[str(row, "run_id")]
		if page == nil || row["tool_id"] != "core.knowledge.objects" || row["status"] != "COMPLETED" || str(obj(row, "arguments"), "aspect") == "" || boolean(row, "context_compacted") {
			continue
		}
		result := obj(row, "result")
		delete(result, "next_page")
		delete(result, "next_offset")
		delete(result, "instruction_ref")
		result["source_page"] = workflowClone(page)
		result["instruction"] = "Страница завершённого обхода: все страницы этого перечня уже прочитаны, см. source_coverage по coverage_index. Исторические курсоры исходного JSON доступны через metadata_reader; они не являются оставшейся работой. complete_cards содержит полные исходные тексты; cards сохраняет признаки усечения и продолжения отдельных карточек. Проверяй содержание по этим текстам. " + chatFacetValueSetInstruction
	}
	if len(rows) > 0 {
		input["observations"] = rows
		chatIndexFacetInstructions(input, rows)
	}
}
