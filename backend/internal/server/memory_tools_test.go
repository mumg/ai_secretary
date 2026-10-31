package server

import (
	"context"
	"strings"
	"testing"
)

func TestChatCanRememberNaturalRequestAndReuseKnowledgeInAnotherSession(t *testing.T) {
	s := testServer(t)
	search := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			if search {
				return M{"action": "call", "tool_id": "core.memory.search", "arguments": M{"query": "NEUTRAL_RULE_42"}}
			}
			return M{"action": "call", "tool_id": "core.memory.save", "arguments": M{"title": "Правило расчёта", "kind": "preference", "content": "NEUTRAL_RULE_42: округлять результат до двух знаков."}}
		}
		result := obj(obs[len(obs)-1], "result")
		if search {
			if obs[len(obs)-1]["tool_id"] == "core.memory.search" {
				items := workflowRecords(result["items"])
				if len(items) != 1 {
					t.Error("saved knowledge was not found in another chat", len(items))
					return M{"action": "answer", "answer": "No memory"}
				}
				return M{"action": "call", "tool_id": "core.memory.read", "arguments": M{"id": items[0]["id"]}}
			}
			if !strings.Contains(str(result, "text"), "двух знаков") {
				t.Error("memory read lost knowledge")
			}
		} else if !boolean(result, "saved") || num(result, "count") != 1 {
			t.Error("memory save was not executed", result)
		}
		return M{"action": "answer", "answer": "Правило сохранено и доступно для расчётов."}
	})
	for i := 0; i < 2; i++ {
		search = i == 1
		query := "Пожалуйста, запомни для будущих расчётов правило округления до двух знаков"
		if search {
			query = "Найди сохранённое правило NEUTRAL_RULE_42 и используй его для следующего расчёта"
		}
		session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
		turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": query, "session_id": session["id"]}, 202).(map[string]any))
		s.processChat(t.Context())
		pumpToolWorkflow(t, s, 25)
		row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
		if row["status"] != "COMPLETED" {
			t.Fatal("memory tool workflow did not finish", row["status"], row["error"])
		}
	}
}

func TestMemoryImportsLargeToolTextWithoutFileReferenceOrReplayDuplicates(t *testing.T) {
	s := testServer(t)
	source := startStandaloneToolRun(t, s, workflowLinear([]string{"core.trigger", "core.finish"}))
	s.drainWorkflow(context.Background(), source)
	content := strings.Repeat("CAP-100 | Нейтральная возможность | Описание для будущего сопоставления.\n", 2500) + "CAP-999 | Оформление тестового продукта"
	policyJob(t, s, func(q *request) {
		run := q.wfOne("SELECT * FROM wf_runs WHERE id=$1", source)
		q.wfExec(`UPDATE wf_runs SET output=jsonb_set(output,'{context}',$2::jsonb) WHERE id=$1`, source, workflowJSON(M{"file_id": newID(), "download_url": "/api/v1/files/synthetic/download", "tool_result": M{"text": content, "truncated": false, "format": "xlsx"}}))
		args := M{"title": "Справочник возможностей", "source_run_id": source, "kind": "summary"}
		step := M{"id": newID()}
		first := q.memoryToolSave(args, M{}, step, run)
		second := q.memoryToolSave(args, M{}, step, run)
		if num(first, "count") < 4 || num(first, "count") != num(second, "count") {
			t.Fatal("large memory was not partitioned consistently")
		}
		rows := q.rows("SELECT * FROM memory_entries ORDER BY title")
		if len(rows) != len(workflowRecords(first["items"])) {
			t.Fatal("replayed operation duplicated memory")
		}
		actual := ""
		for _, row := range rows {
			actual += str(row, "content")
			if row["origin_document_id"] != nil || strings.Contains(str(row, "content"), "/api/v1/files/") {
				t.Fatal("memory retained a source-file reference")
			}
		}
		if actual != content {
			t.Fatal("not all extracted data was preserved")
		}
		env := M{"original": M{}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"query": "CAP-999"}}, env, M{}, run)
		if len(workflowRecords(obj(obj(env, "context"), "tool_result")["items"])) != 1 {
			t.Fatal("tail of imported reference data is not searchable")
		}
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE kind='memory'"), "n") != float64(len(rows)) {
			t.Fatal("saved knowledge was not queued for RAG")
		}
	})
}

func TestMemorySearchRespectsProjectAndInactiveState(t *testing.T) {
	s := testServer(t)
	a := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Test A"}, 201).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Test B"}, 201).(map[string]any))
	memoryFixture(t, s, "Synthetic private", "PRIVATE_TOKEN_42", "ACTIVE", a["id"], nil)
	memoryFixture(t, s, "Synthetic inactive", "PRIVATE_TOKEN_42", "REVIEW", nil, nil)
	policyJob(t, s, func(q *request) {
		env := M{"original": M{"tag_ids": []string{str(b, "id")}}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"query": "PRIVATE_TOKEN_42"}}, env, M{}, M{})
		if len(workflowRecords(obj(obj(env, "context"), "tool_result")["items"])) != 0 {
			t.Fatal("another project's or inactive knowledge leaked")
		}
	})
}
