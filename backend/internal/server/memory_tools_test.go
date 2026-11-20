package server

import (
	"context"
	"fmt"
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

func TestMemoryForgetScopesRevisionAndTombstones(t *testing.T) {
	s := testServer(t)
	a := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic private project"}, 201).(map[string]any))
	private := memoryFixture(t, s, "Private fixture", "PRIVATE-FORGET-701", "ACTIVE", a["id"], nil)
	entry := memoryFixture(t, s, "Common fixture", "COMMON-FORGET-702", "ACTIVE", nil, nil)
	apply := func(q *request, id any, revision any) M {
		env := M{"original": M{}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.forget", Parameters: M{"id": id, "revision": revision, "scope": "common"}}, env, M{}, M{})
		return obj(obj(env, "context"), "tool_result")
	}
	policyJob(t, s, func(q *request) {
		if boolean(apply(q, private["id"], private["revision"]), "deleted") {
			t.Fatal("Unselected project's memory was deleted")
		}
	})
	_, err := s.job(t.Context(), func(q *request) bool { apply(q, entry["id"], 9); return true })
	if api, ok := err.(apiError); !ok || api.Status != 409 {
		t.Fatal("Stale deletion did not fail with a conflict", err)
	}
	policyJob(t, s, func(q *request) {
		if !boolean(apply(q, entry["id"], entry["revision"]), "deleted") {
			t.Fatal("Deletion did not execute")
		}
		if boolean(apply(q, entry["id"], entry["revision"]), "deleted") {
			t.Fatal("Repeated deletion claimed a new change")
		}
		if num(q.one("SELECT count(*) n FROM rag_documents WHERE kind='memory' AND origin_id=$1", entry["id"]), "n") != 0 {
			t.Fatal("Forgotten memory remains in search index")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE id=$1", private["id"])) != 1 {
			t.Fatal("Unrelated memory changed")
		}
		doc := q.ragPutDocument("thread", "synthetic-forget-origin", "", "", "Derived fixture", "DERIVED-FORGET-703", M{})
		q.ragRememberAnalysis(doc)
		derived := q.one("SELECT * FROM memory_entries WHERE origin_document_id=$1", doc["id"])
		if !boolean(apply(q, derived["id"], derived["revision"]), "deleted") {
			t.Fatal("Derived memory was not deleted")
		}
		q.ragRememberAnalysis(doc)
		if num(q.one("SELECT count(*) n FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "n") != 0 {
			t.Fatal("Forgotten automatic memory was reconstructed")
		}
		if num(q.one("SELECT count(*) n FROM memory_forgotten"), "n") != 1 {
			t.Fatal("Missing automatic-memory tombstone")
		}
	})
}

func TestMemoryReadLocatesFactBeyondFirstPage(t *testing.T) {
	s := testServer(t)
	entry := memoryFixture(t, s, "Synthetic long reference", strings.Repeat("Нейтральная строка справочника.\n", 800)+"TARGET-MEMORY-806: проверка занимает 37 дней.", "ACTIVE", nil, nil)
	policyJob(t, s, func(q *request) {
		env := M{"original": M{}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.read", Parameters: M{"id": entry["id"], "query": "target-memory-806", "limit": 1000}}, env, M{}, M{})
		result := obj(obj(env, "context"), "tool_result")
		if !boolean(result, "match_found") || !strings.Contains(str(result, "text"), "37 дней") || num(result, "offset") < 8000 {
			t.Fatal("Targeted read failed to locate a distant fact", result)
		}
		if strings.Contains(str(result, "instruction"), "run_id") || result["id"] != entry["id"] {
			t.Fatal("Memory reader returned another tool's cursor instructions", result)
		}
	})
}

func TestChatCanForgetSelectedMemoryThroughToolWorkflow(t *testing.T) {
	s := testServer(t)
	entry := memoryFixture(t, s, "Synthetic selected rule", "FORGET-WORKFLOW-704", "ACTIVE", nil, nil)
	other := memoryFixture(t, s, "Synthetic retained rule", "KEEP-WORKFLOW-705", "ACTIVE", nil, nil)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			return M{"action": "call", "tool_id": "core.memory.search", "arguments": M{"query": "FORGET-WORKFLOW-704"}}
		}
		last := obs[len(obs)-1]
		if last["tool_id"] == "core.memory.search" {
			items := workflowRecords(obj(last, "result")["items"])
			return M{"action": "call", "tool_id": "core.memory.forget", "arguments": pick(items[0], "id", "revision")}
		}
		if !boolean(obj(last, "result"), "deleted") {
			t.Error("Workflow failed to delete selected memory", last)
		}
		return M{"action": "answer", "answer": "Выбранная запись удалена."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Удали из памяти только FORGET-WORKFLOW-704"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 25)
	policyJob(t, s, func(q *request) {
		if q.get("chat_requests", turn["id"])["status"] != "COMPLETED" {
			t.Error("Chat deletion did not finish")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE id=$1", entry["id"])) != 0 || len(q.rows("SELECT id FROM memory_entries WHERE id=$1", other["id"])) != 1 {
			t.Error("Chat deleted the wrong memory")
		}
	})
}

func TestMemorySearchMatchesAllWordsAndPagesThroughMany(t *testing.T) {
	s := testServer(t)
	for i := 1; i <= 23; i++ {
		call(t, s, "POST", "/api/v1/memory", M{"title": fmt.Sprintf("Карточка DEMO_%02d", i), "content": fmt.Sprintf("Технологический стек продукта DEMO_%02d: Go 1.%d, PostgreSQL.", i, i), "kind": "summary"}, 201)
	}
	call(t, s, "POST", "/api/v1/memory", M{"title": "Посторонняя запись", "content": "Регламент хранения журналов.", "kind": "summary"}, 201)
	space := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационное пространство"}, 201).(map[string]any))
	ragJob(t, s, func(q *request) {
		search := func(query string, offset int) M {
			env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
			q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"query": query, "offset": offset}}, env, M{}, M{})
			return obj(obj(env, "context"), "tool_result")
		}
		// Words in another order and other endings still match.
		first := search("стеки продуктов PostgreSQL", 0)
		if num(first, "total") != 23 || len(workflowRecords(first["items"])) != memorySearchPage || num(first, "next_offset") != memorySearchPage {
			t.Fatal("Word search did not find every card or page correctly", first["total"], len(workflowRecords(first["items"])), first["next_offset"])
		}
		rest := search("стеки продуктов PostgreSQL", memorySearchPage)
		if len(workflowRecords(rest["items"])) != 3 || rest["next_offset"] != nil {
			t.Fatal("Last page incomplete", rest)
		}
		if exact := search("DEMO_07", 0); num(exact, "total") != 1 {
			t.Fatal("Identifier search is not exact", exact["total"])
		}
		q.exec("UPDATE memory_entries SET project_id=$1 WHERE title='Карточка DEMO_01'", space["id"])
		env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"query": "DEMO_01", "scope": "common"}}, env, M{}, M{})
		if common := obj(obj(env, "context"), "tool_result"); num(common, "total") != 1 || common["outside_common_total"] != nil {
			t.Fatal("Root search should return the matching project entry in one call", common)
		}
		if none := search("стек регламент", 0); num(none, "total") != 0 {
			t.Fatal("A card must contain every word", none["total"])
		}
	})
}
