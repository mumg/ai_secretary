package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMemoryRealModelUsesCurrentAcceptedDecision(t *testing.T) {
	url := os.Getenv("MEMORY_REAL_LLM_URL")
	if url == "" {
		t.Skip("set MEMORY_REAL_LLM_URL to test a real local Ollama model with synthetic memory")
	}
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	model := os.Getenv("MEMORY_REAL_LLM_MODEL")
	if model == "" {
		model = "qwen3:4b"
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": url, "model": model, "context_length": 16384, "temperature": 0, "max_output_tokens": 0}}}, 200)
	entry := memoryFixture(t, s, "Synthetic backup channel", "В синтетическом проекте код резервного канала — COBALT-593.", "ACTIVE", nil, nil)
	query := "Какой код резервного канала принят в синтетическом проекте? Назови код и источник."
	for i, token := range []string{"COBALT-593", "AMBER-827"} {
		if i == 1 {
			call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "content": "Новое принятое решение: в синтетическом проекте код резервного канала — AMBER-827; прежний код отменён."}, 200)
		}
		ragJob(t, s, func(q *request) {
			answer := q.archiveAnswer(M{"query": query, "tag_ids": []string{}}, nil)
			if !strings.Contains(strings.ToUpper(str(answer, "answer")), token) || len(answer["references"].([]M)) == 0 {
				t.Fatalf("real model did not use current synthetic memory: expected=%s answer=%s", token, str(answer, "answer"))
			}
			if i == 1 && strings.Contains(strings.ToUpper(str(answer, "answer")), "COBALT-593") {
				t.Fatal("real model reused superseded memory")
			}
		})
	}
	call(t, s, "DELETE", "/api/v1/memory/"+str(entry, "id"), nil, 204)
	ragJob(t, s, func(q *request) {
		answer := q.archiveAnswer(M{"query": query, "tag_ids": []string{}}, nil)
		if len(answer["references"].([]M)) != 0 || strings.Contains(str(answer, "answer"), "827") {
			t.Fatal("forgotten decision remained available")
		}
	})
}

type memoryPromptProbe struct {
	sync.Mutex
	inputs []M
}

func (p *memoryPromptProbe) snapshot() []M {
	p.Lock()
	defer p.Unlock()
	return append([]M{}, p.inputs...)
}
func memoryCaptureModel(t *testing.T, s *Server) *memoryPromptProbe {
	t.Helper()
	p := &memoryPromptProbe{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		messages := body["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		p.Lock()
		p.inputs = append(p.inputs, input)
		p.Unlock()
		answer := "Synthetic conversational answer"
		if input["classification_only"] == true {
			answer = `{"category":"search"}`
		} else if input["workflow_inventory"] != nil {
			answer = `{"operation":"none","workflow_id":"","name":"","request":"","questions":[]}`
		} else if candidates, ok := input["candidates"].([]any); ok {
			ids := []string{}
			for _, raw := range candidates {
				ids = append(ids, str(M(raw.(map[string]any)), "reference_id"))
			}
			answer = string(must(json.Marshal(M{"reference_ids": ids})))
		} else if records, ok := input["records"].([]any); ok && len(records) > 0 {
			row := M(records[0].(map[string]any))
			answer = str(row, "body") + " [" + str(row, "reference_id") + "]"
		}
		writeJSON(w, 200, M{"message": M{"content": answer}, "done": true, "done_reason": "stop"})
	}))
	t.Cleanup(upstream.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "synthetic-memory-model", "context_length": 32768}}}, 200)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	return p
}
func memoryFixture(t *testing.T, s *Server, title, content, status string, project any, expires any) M {
	t.Helper()
	body := M{"title": title, "content": content, "status": status, "kind": "decision", "project_id": project}
	if expires != nil {
		body["expires_at"] = expires
	}
	return M(call(t, s, "POST", "/api/v1/memory", body, 201).(map[string]any))
}
func memoryLastAnswer(t *testing.T, p *memoryPromptProbe) M {
	t.Helper()
	rows := p.snapshot()
	for i := len(rows) - 1; i >= 0; i-- {
		if _, ok := rows[i]["records"]; ok {
			return rows[i]
		}
	}
	t.Fatal("model received no answer envelope")
	return nil
}
func TestMemoryContextIncludesOnlyEffectiveScopedEntries(t *testing.T) {
	s := testServer(t)
	probe := memoryCaptureModel(t, s)
	parent := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic parent"}, 201).(map[string]any))
	child := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic child", "parent_id": parent["id"]}, 201).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic other"}, 201).(map[string]any))
	common := memoryFixture(t, s, "Common protocol", "COMMON_COBALT_PROTOCOL", "ACTIVE", nil, nil)
	project := memoryFixture(t, s, "Child protocol", "CHILD_AMBER_PROTOCOL", "ACTIVE", child["id"], nil)
	memoryFixture(t, s, "Other protocol", "OTHER_SCOPE_DO_NOT_USE", "ACTIVE", other["id"], nil)
	for _, status := range []string{"REVIEW", "PROPOSED", "CANCELLED", "SUPERSEDED"} {
		memoryFixture(t, s, status, "NOT_EFFECTIVE_"+status, status, child["id"], nil)
	}
	memoryFixture(t, s, "Expired", "EXPIRED_DO_NOT_USE", "ACTIVE", child["id"], time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	var answer M
	ragJob(t, s, func(q *request) {
		answer = q.archiveAnswer(M{"query": "Какой протокол использовать?", "tag_ids": []string{str(parent, "id")}}, nil)
	})
	raw := string(must(json.Marshal(memoryLastAnswer(t, probe)["records"])))
	for _, wanted := range []string{"COMMON_COBALT_PROTOCOL", "CHILD_AMBER_PROTOCOL"} {
		if !strings.Contains(raw, wanted) {
			t.Fatal("effective memory missing", wanted)
		}
	}
	for _, blocked := range []string{"OTHER_SCOPE_DO_NOT_USE", "NOT_EFFECTIVE_", "EXPIRED_DO_NOT_USE"} {
		if strings.Contains(raw, blocked) {
			t.Fatal("ineffective memory leaked", blocked)
		}
	}
	refs := answer["references"].([]M)
	if len(refs) == 0 || (refs[0]["id"] != project["id"] && refs[0]["id"] != common["id"]) {
		t.Fatal("memory provenance absent")
	}
	ragJob(t, s, func(q *request) {
		q.archiveAnswer(M{"query": "Какой общий протокол?", "tag_ids": []string{}}, nil)
	})
	raw = string(must(json.Marshal(memoryLastAnswer(t, probe)["records"])))
	if !strings.Contains(raw, "COMMON_COBALT_PROTOCOL") || !strings.Contains(raw, "CHILD_AMBER_PROTOCOL") || !strings.Contains(raw, "OTHER_SCOPE_DO_NOT_USE") {
		t.Fatal("root scope lost descendant memory")
	}
	ragJob(t, s, func(q *request) {
		q.archiveAnswer(M{"query": "Какие протоколы во всех проектах?", "all_projects": true}, nil)
	})
	raw = string(must(json.Marshal(memoryLastAnswer(t, probe)["records"])))
	if !strings.Contains(raw, "OTHER_SCOPE_DO_NOT_USE") {
		t.Fatal("all-project scope lost another project's active memory")
	}
}
func TestMemoryEditsAndForgettingReplaceSavedConversationContext(t *testing.T) {
	s := testServer(t)
	entry := memoryFixture(t, s, "Synthetic access rule", "CURRENT_ACCESS_COBALT_593", "ACTIVE", nil, nil)
	var prompt M
	chatWorkflowModel(t, s, func(input M) any {
		prompt = input
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.memory.search", "arguments": M{"query": "Synthetic access rule"}}
		}
		items := workflowRecords(obj(observations[len(observations)-1], "result")["items"])
		if len(items) == 1 {
			return str(items[0], "snippet")
		}
		if len(items) > 1 {
			t.Error("obsolete memory was returned")
		}
		return "Правило отсутствует."
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	send := func(query string) M {
		t.Helper()
		r := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any))
		if !s.processChat(context.Background()) {
			t.Fatal("chat request not processed")
		}
		pumpToolWorkflow(t, s, 20)
		row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(r, "id"), nil, 200).(map[string]any))
		if row["status"] != "COMPLETED" {
			t.Fatal(row["status"], row["error"])
		}
		return row
	}
	first := send("Какое правило доступа действует?")
	if !strings.Contains(str(first, "answer"), "CURRENT_ACCESS_COBALT_593") {
		t.Fatal("memory did not reach answer")
	}
	call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "content": "CURRENT_ACCESS_AMBER_827"}, 200)
	second := send("Уточни действующее правило")
	raw := string(workflowJSON(prompt))
	if !strings.Contains(str(second, "answer"), "CURRENT_ACCESS_AMBER_827") || strings.Contains(raw, "CURRENT_ACCESS_COBALT_593") || len(workflowRecords(prompt["history"])) != 0 {
		t.Fatal("edited memory reused obsolete conversation context")
	}
	call(t, s, "DELETE", "/api/v1/memory/"+str(entry, "id"), nil, 204)
	last := send("Какое правило осталось?")
	raw = string(workflowJSON(prompt))
	if last["answer"] != "Правило отсутствует." || strings.Contains(raw, "CURRENT_ACCESS_") || len(workflowRecords(prompt["history"])) != 0 {
		t.Fatal("forgotten memory remained in the next model prompt")
	}
}

func TestMemoryVectorIndexExcludesInactiveExpiredAndOtherScopes(t *testing.T) {
	s := testServer(t)
	fakeRAGEmbed(t)
	a := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic index scope A"}, 201).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic index scope B"}, 201).(map[string]any))
	common := memoryFixture(t, s, "Common protocol", "cobalt common protocol", "ACTIVE", nil, nil)
	project := memoryFixture(t, s, "Project protocol", "cobalt project protocol", "ACTIVE", a["id"], nil)
	memoryFixture(t, s, "Other protocol", "cobalt other protocol", "ACTIVE", b["id"], nil)
	for _, status := range []string{"REVIEW", "PROPOSED", "CANCELLED", "SUPERSEDED"} {
		memoryFixture(t, s, "Inactive protocol", "cobalt inactive protocol", status, a["id"], nil)
	}
	memoryFixture(t, s, "Expired protocol", "cobalt expired protocol", "ACTIVE", a["id"], time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	for i := 0; i < 8; i++ {
		if !s.processRAG(context.Background()) {
			t.Fatal("memory document was not indexed")
		}
	}
	search := func() []any {
		t.Helper()
		result := M(call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt protocol", "project_ids": []string{str(a, "id")}}, 200).(map[string]any))
		if str(result, "mode") != "hybrid" {
			t.Fatal("vector retrieval did not run")
		}
		return result["items"].([]any)
	}
	items := search()
	if len(items) != 2 {
		t.Fatalf("unexpected effective memory candidates: %d", len(items))
	}
	for _, raw := range items {
		row := M(raw.(map[string]any))
		if row["origin_id"] != common["id"] && row["origin_id"] != project["id"] {
			t.Fatal("vector search leaked ineffective or other-scope memory")
		}
	}
	call(t, s, "DELETE", "/api/v1/memory/"+str(project, "id"), nil, 204)
	if len(search()) != 1 {
		t.Fatal("forgotten vector remained searchable")
	}
	call(t, s, "PATCH", "/api/v1/memory/"+str(common, "id"), M{"revision": 1, "expires_at": time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)}, 200)
	if len(search()) != 0 {
		t.Fatal("newly expired memory remained searchable through old vectors")
	}
}
func TestMemoryAutoPopulationPreservesDecisionsAndRequiresReview(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	call(t, s, "PUT", "/api/v1/external-task-sources/memory_auto_sample", M{"label": "Synthetic analysis source"}, 200)
	a := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic scope A"}, 201).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic scope B"}, 201).(map[string]any))
	var thread M
	ragJob(t, s, func(q *request) {
		q.tags("memory_auto_sample", []any{a["id"], b["id"]})
		now := time.Now().UTC()
		thread = q.insert("conversation_threads", M{"source_id": "memory_auto_sample", "source_type": "external_tasks", "thread_external_id": "synthetic-decision-thread", "title": "Synthetic design decision", "summary": "THREAD_DECISION_USE_TLS", "topics": []M{{"decisions": []M{{"text": "THREAD_DECISION_USE_TLS"}}}}, "first_event_at": now, "last_event_at": now})
		event := q.createEvent(M{"source_id": "memory_auto_sample", "source_type": "mts_link", "external_id": "synthetic-result", "event_type": "meeting_transcript", "body": "Synthetic meeting decisions", "occurred_at": now, "content_hash": "synthetic-result"})
		q.insert("meeting_results", M{"source_id": "memory_auto_sample", "source_event_id": event["id"], "transcript_id": "synthetic-result", "event_session_id": "synthetic-session", "origin_type": "mts_transcript", "title": "Synthetic meeting summary", "starts_at": now, "ends_at": now.Add(time.Hour), "transcript_status": "ready", "mts_link_keys": []string{}, "summary": "MEETING_SUMMARY", "decisions": []string{"MEETING_DECISION_PORT_8443"}, "agreements": []string{"MEETING_AGREEMENT_TEST_BEFORE_RELEASE"}})
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 0 {
			t.Fatal("unexpected memory before background indexing")
		}
	})
	for i := 0; i < 2; i++ {
		if !s.processRAG(context.Background()) {
			t.Fatal("analysis summary not indexed")
		}
	}
	var entry M
	ragJob(t, s, func(q *request) {
		rows := q.rows("SELECT * FROM memory_entries ORDER BY title,project_id")
		if len(rows) != 4 {
			t.Fatalf("expected four project-scoped proposals, got %d", len(rows))
		}
		for _, r := range rows {
			if str(r, "status") != "REVIEW" || str(r, "kind") != "summary" {
				t.Fatal("generated memory became effective without confirmation")
			}
		}
		raw := string(must(json.Marshal(rows)))
		for _, token := range []string{"THREAD_DECISION_USE_TLS", "MEETING_DECISION_PORT_8443", "MEETING_AGREEMENT_TEST_BEFORE_RELEASE"} {
			if !strings.Contains(raw, token) {
				t.Fatal("analysis decision omitted", token)
			}
		}
		if len(q.ragActiveMemory([]string{str(a, "id")}, false)) != 0 {
			t.Fatal("unconfirmed memory used as active context")
		}
		entry = q.one("SELECT * FROM memory_entries WHERE origin_document_id=(SELECT id FROM rag_documents WHERE kind='thread' AND origin_id=$1) AND project_id=$2", thread["id"], a["id"])
	})
	call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "status": "ACTIVE"}, 200)
	ragJob(t, s, func(q *request) {
		if len(q.ragActiveMemory([]string{str(a, "id")}, false)) != 1 || len(q.ragActiveMemory([]string{str(b, "id")}, false)) != 0 {
			t.Fatal("approval lost scope")
		}
		q.update("conversation_threads", thread["id"], M{"summary": "THREAD_DECISION_REPLACED"})
		if len(q.ragActiveMemory([]string{str(a, "id")}, false)) != 0 {
			t.Fatal("changed origin still supplies old memory before reconcile")
		}
		q.ragReconcile()
		row := q.memoryGet(str(entry, "id"))
		if str(row, "status") != "REVIEW" || !boolean(row, "stale") || num(row, "revision") != 3 {
			t.Fatal("changed decision not returned for review")
		}
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 4 {
			t.Fatal("reanalysis duplicated proposals")
		}
	})
}

func TestMemoryEmailAnalysisCreatesDecisionProposalAutomatically(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	const decision = "По синтетическому обсуждению принято решение: резервный канал COBALT-593."
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		result := M{"summary": decision, "thread_summary": decision, "categories": []string{}, "keywords": []string{}, "people": []string{}, "organizations": []string{}, "decisions": []string{decision}, "agreements": []string{}, "tasks": []M{}, "completion_candidates": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"}}
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(result)))}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-decision-model"}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "memory_decision_mail", "label": "Synthetic decision mail", "source_type": "imap", "enabled": false}, 201)
	call(t, s, "POST", "/api/v1/events", M{"source_id": "memory_decision_mail", "source_type": "imap", "external_id": "synthetic-decision", "thread_external_id": "synthetic-decision-thread", "event_type": "email", "direction": "INCOMING", "body": decision, "subject": "Synthetic backup decision", "author": "sender@example.test", "occurred_at": time.Now().UTC().Format(time.RFC3339)}, 202)
	if !s.processEvent(context.Background()) {
		t.Fatal("incoming decision was not analyzed")
	}
	// Enable the synthetic stored source for index visibility without opening
	// an IMAP connection or requiring real account settings.
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE communication_sources SET enabled=true WHERE id='memory_decision_mail'")
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("analyzed decision was not indexed")
	}
	page := M(call(t, s, "GET", "/api/v1/memory?status=REVIEW", nil, 200).(map[string]any))
	items := page["items"].([]any)
	if len(items) != 1 || !strings.Contains(str(M(items[0].(map[string]any)), "content"), "COBALT-593") {
		t.Fatal("analyzed decision did not automatically become a memory proposal")
	}
	entry := M(items[0].(map[string]any))
	ragJob(t, s, func(q *request) {
		if len(q.ragActiveMemory(nil, false)) != 0 {
			t.Fatal("automatic decision became effective without confirmation")
		}
	})
	call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "status": "ACTIVE"}, 200)
	ragJob(t, s, func(q *request) {
		memory := q.ragActiveMemory(nil, false)
		if len(memory) != 1 || !strings.Contains(str(memory[0], "content"), "COBALT-593") {
			t.Fatal("accepted analyzed decision did not become effective context")
		}
	})
}
