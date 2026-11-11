package server

import (
	"context"
	"strconv"
	"strings"
	"testing"
)

// Each data row of an extracted spreadsheet becomes one card named by its
// first filled field and labelled by the header row; a cell with a line
// break stays in its card.
func TestMemoryTableCardsFromExtractedSheet(t *testing.T) {
	text := "## catalog\n" +
		"A1: name | B1: description | C1: code\n" +
		"A2: Учебная возможность А | B2: Первая строка описания\nвторая строка | C2: CAP.001\n" +
		"A3: Учебная возможность Б | C3: CAP.002\n" +
		"B4: \n" +
		"## other\n" +
		"A1: title | B1: owner\n" +
		"A2: Тестовая запись | B2: Вымышленный отдел"
	cards := memoryTableCards(text)
	if len(cards) != 3 {
		t.Fatalf("cards=%d: %+v", len(cards), cards)
	}
	if cards[0].title != "Учебная возможность А" || !strings.Contains(cards[0].content, "description: Первая строка описания\nвторая строка") || !strings.Contains(cards[0].content, "code: CAP.001") || !strings.Contains(cards[0].content, "Лист: catalog") {
		t.Fatalf("first card: %+v", cards[0])
	}
	if strings.Contains(cards[1].content, "description") || cards[2].title != "Тестовая запись" || !strings.Contains(cards[2].content, "owner: Вымышленный отдел") {
		t.Fatalf("cards: %+v", cards)
	}
}

func TestMemorySaveStoresTableRowsAsCards(t *testing.T) {
	s := testServer(t)
	source := startStandaloneToolRun(t, s, workflowLinear([]string{"core.trigger", "core.finish"}))
	s.drainWorkflow(context.Background(), source)
	content := "## catalog\nA1: name | B1: code\n"
	for i := 0; i < 30; i++ {
		content += "A" + strconv.Itoa(i+2) + ": Учебная возможность " + strconv.Itoa(i) + " | B" + strconv.Itoa(i+2) + ": CAP." + strconv.Itoa(i) + "\n"
	}
	policyJob(t, s, func(q *request) {
		run := q.wfOne("SELECT * FROM wf_runs WHERE id=$1", source)
		q.wfExec(`UPDATE wf_runs SET output=jsonb_set(output,'{context}',$2::jsonb) WHERE id=$1`, source, workflowJSON(M{"tool_result": M{"text": content, "truncated": false, "format": "xlsx"}}))
		step := M{"id": newID()}
		args := M{"title": "Справочник", "source_run_id": source, "records": "table_rows"}
		first := q.memoryToolSave(args, M{}, step, run)
		second := q.memoryToolSave(args, M{}, step, run)
		if num(first, "count") != 30 || num(second, "count") != 30 || len(workflowRecords(first["items"])) != 20 || num(first, "items_omitted") != 10 {
			t.Fatalf("unexpected result: %v", first)
		}
		rows := q.rows("SELECT title,content FROM memory_entries ORDER BY title")
		if len(rows) != 30 || str(rows[0], "title") != "Учебная возможность 0" || !strings.Contains(str(rows[0], "content"), "code: CAP.0") {
			t.Fatalf("cards were not stored once each: %d %v", len(rows), rows[0])
		}
	})
}
