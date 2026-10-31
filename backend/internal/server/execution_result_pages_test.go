package server

import (
	"context"
	"strings"
	"testing"
)

func TestOfficeResultSearchSkipsUnrelatedPages(t *testing.T) {
	short := executionResultPage(M{"text": strings.Repeat("Я", 500) + "НАЙДЕНО" + strings.Repeat("Я", 500)}, M{"query": "НАЙДЕНО", "limit": 100})
	if !strings.Contains(str(short, "text"), "НАЙДЕНО") {
		t.Fatal("search context consumed the whole page")
	}
	text := strings.Repeat("Нейтральные сведения о процессе.\n", 5000) + "CAP-042 | Продажа SIM-карты | Оформить новый договор\n" + strings.Repeat("Другие сведения.\n", 1000)
	result := executionResultPage(M{"text": text, "truncated": true}, M{"run_id": "synthetic-source", "query": "продажа sim-карты", "limit": 1000})
	if !boolean(result, "match_found") || !strings.Contains(str(result, "text"), "CAP-042") || num(result, "offset") < 100000 || !boolean(result, "source_truncated") {
		t.Fatal("target search did not jump to relevant Unicode text", pick(result, "offset", "match_found", "source_truncated"))
	}
	last := executionResultPage(M{"text": text}, M{"run_id": "synthetic-source", "query": "отсутствующая строка"})
	if boolean(last, "match_found") || last["next_offset"] != nil || str(last, "text") != "" {
		t.Fatal("not-found search invites indefinite paging")
	}
}

func TestOfficeResultPagingExcludesAccumulatedWorkflowContext(t *testing.T) {
	s := testServer(t)
	id := startStandaloneToolRun(t, s, workflowLinear([]string{"core.trigger", "core.finish"}))
	s.drainWorkflow(context.Background(), id)
	policyJob(t, s, func(q *request) {
		source := M{"previous_pages": strings.Repeat("Ненужная история. ", 10000), "tool_result": M{"text": "CAP-042 | Продажа SIM-карты | Оформление договора", "truncated": false}}
		q.wfExec(`UPDATE wf_runs SET output=jsonb_set(output,'{context}',$2::jsonb) WHERE id=$1`, id, workflowJSON(source))
		env := M{"context": M{}}
		q.workflowExecutionTool(workflowNode{Type: "core.execution.result", Parameters: M{"run_id": id, "query": "SIM"}}, env, M{}, q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, id))
		result := obj(obj(env, "context"), "tool_result")
		if str(result, "text") != "CAP-042 | Продажа SIM-карты | Оформление договора" || result["next_offset"] != nil || !boolean(result, "match_found") {
			t.Fatal("Office text is wrapped in accumulated workflow context", pick(result, "total", "next_offset", "match_found"))
		}
	})
}
