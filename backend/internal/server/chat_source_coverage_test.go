package server

import (
	"fmt"
	"testing"
)

func syntheticCoveragePage(scope string, offset, total, count int, next any) M {
	items := []M{}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("%s_%d", scope, offset+i)
		items = append(items, M{"id": id, "cards": []M{{"key": id + ".stack", "text": "DemoRuntime 3.2", "truncated": false, "offset": 0, "next_offset": nil}}})
	}
	return M{"tool_id": "core.knowledge.objects", "status": "COMPLETED", "run_id": newID(), "arguments": M{"within": scope, "aspect": "tech_stack", "offset": offset}, "result": M{"items": items, "total": total, "next_offset": next}}
}

func TestChatSourceCoverageClosedChainsAreStructuralFacts(t *testing.T) {
	rows := []M{syntheticCoveragePage("DEMO", 4, 5, 1, nil), syntheticCoveragePage("DEMO", 0, 5, 2, 2), syntheticCoveragePage("DEMO", 2, 5, 2, 4), {"tool_id": "core.execution.result", "status": "COMPLETED", "run_id": newID(), "arguments": M{"run_id": newID()}, "result": M{"next_offset": 4000, "text": "JSON page"}}}
	before := hash(rows)
	coverage := chatKnowledgeSourceCoverage(rows)
	if len(coverage) != 1 || coverage[0]["complete"] != true || num(coverage[0], "listed_objects") != 5 || num(coverage[0], "listed_cards") != 5 || num(coverage[0], "partial_cards_at_listing") != 0 || len(workflowRecords(coverage[0]["chain"])) != 3 || hash(rows) != before {
		t.Fatal("closed out-of-order record pages were confused with JSON readback cursors", coverage)
	}
	// The same enumeration remains closed in the compact full-text view.
	for _, row := range rows {
		chatCompactKnowledgeFacetCards(row)
	}
	if got := chatKnowledgeSourceCoverage(rows); len(got) != 1 || got[0]["complete"] != true || num(got[0], "listed_objects") != 5 {
		t.Fatal("compact metadata lost record coverage", got)
	}
}

func TestChatSourceCoverageRejectsGapsAndChangedFilters(t *testing.T) {
	for _, kind := range []string{"middle", "first", "total", "link", "duplicate", "filters", "request", "malformed", "missing_next"} {
		t.Run(kind, func(t *testing.T) {
			rows := []M{syntheticCoveragePage("DEMO", 0, 5, 2, 2), syntheticCoveragePage("DEMO", 2, 5, 2, 4), syntheticCoveragePage("DEMO", 4, 5, 1, nil)}
			switch kind {
			case "middle":
				rows = append(rows[:1], rows[2])
			case "first":
				rows = rows[1:]
			case "total":
				obj(rows[1], "result")["total"] = 6
			case "link":
				obj(rows[0], "result")["next_offset"] = 3
			case "duplicate":
				items := workflowRecords(obj(rows[1], "result")["items"])
				items[0]["id"] = "DEMO_0"
				obj(rows[1], "result")["items"] = items
			case "filters":
				obj(rows[1], "arguments")["level"] = "контейнер"
			case "request":
				rows[1]["execution"] = M{"request_id": newID()}
			case "malformed":
				obj(rows[0], "result")["next_offset"] = "2"
			case "missing_next":
				delete(obj(rows[2], "result"), "next_offset")
			}
			for _, group := range chatKnowledgeSourceCoverage(rows) {
				if group["complete"] == true {
					t.Fatal("an invalid page chain was accepted", kind, group)
				}
			}
		})
	}
}

func TestChatSourceCoverageDoesNotProveCardContent(t *testing.T) {
	row := syntheticCoveragePage("DEMO", 0, 1, 1, nil)
	items := workflowRecords(obj(row, "result")["items"])
	cards := workflowRecords(items[0]["cards"])
	cards[0]["truncated"] = true
	cards[0]["next_offset"] = 100
	items[0]["cards"] = cards
	obj(row, "result")["items"] = items
	got := chatKnowledgeSourceCoverage([]M{row})[0]
	if got["complete"] != true || num(got, "partial_cards_at_listing") != 1 {
		t.Fatal("record-list coverage was confused with full card content", got)
	}
	empty := chatKnowledgeSourceCoverage([]M{syntheticCoveragePage("EMPTY", 0, 0, 0, nil)})
	if len(empty) != 1 || empty[0]["complete"] != true || num(empty[0], "listed_objects") != 0 {
		t.Fatal("empty source enumeration was not closed", empty)
	}
}

func TestChatClosedSourcePageViewPreservesFactsAndPendingWork(t *testing.T) {
	rows := []M{syntheticCoveragePage("CLOSED", 0, 3, 2, 2), syntheticCoveragePage("OPEN", 0, 3, 2, 2), syntheticCoveragePage("CLOSED", 2, 3, 1, nil)}
	items := workflowRecords(obj(rows[0], "result")["items"])
	cards := workflowRecords(items[0]["cards"])
	cards[0]["truncated"], cards[0]["next_offset"] = true, 100
	items[0]["cards"] = cards
	obj(rows[0], "result")["items"] = items
	before := hash(rows)
	input := M{"completion_review": true, "observations": rows}
	packed, err := packChatInput(input, "Review evidence", nil, 64000, 8000)
	if err != nil || hash(rows) != before {
		t.Fatal("view changed durable source results", err)
	}
	visible := workflowRecords(packed["observations"])
	closed, open := obj(visible[0], "result"), obj(visible[1], "result")
	if _, active := closed["next_offset"]; active || closed["next_page"] != nil || !boolean(obj(closed, "source_page"), "collection_complete") {
		t.Fatal("completed traversal still offers an outstanding page action", closed)
	}
	if num(open, "next_offset") != 2 || obj(open, "next_page")["tool_id"] != "core.knowledge.objects" || boolean(obj(open, "source_page"), "collection_complete") {
		t.Fatal("unfinished source continuation was hidden", open)
	}
	partial := workflowRecords(workflowRecords(closed["items"])[0]["cards"])[0]
	if partial["truncated"] != true || num(partial, "next_offset") != 100 || str(partial, "text") != "DemoRuntime 3.2" {
		t.Fatal("completed object traversal concealed incomplete card content", partial)
	}
	for _, page := range visible {
		for _, item := range workflowRecords(obj(page, "result")["items"]) {
			for _, text := range obj(item, "complete_cards") {
				if text != "DemoRuntime 3.2" {
					t.Fatal("source text changed", text)
				}
			}
		}
	}
	// A saved model view can be packed again without losing structural proof.
	repacked, err := packChatInput(packed, "Review evidence", nil, 64000, 8000)
	if err != nil || hash(repacked["source_coverage"]) != hash(packed["source_coverage"]) {
		t.Fatal("repacking changed the source traversal proof", err)
	}
	planning, err := packChatInput(M{"pipeline_phase": "planning", "observations": rows}, "Plan", nil, 64000, 8000)
	if err != nil || num(obj(workflowRecords(planning["observations"])[0], "result"), "next_offset") != 2 {
		t.Fatal("execution/planning source contract was changed", err)
	}
}
