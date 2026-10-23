package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMailMemoryRealModelIdentifiesChangedDecision(t *testing.T) {
	url := os.Getenv("MEMORY_REAL_LLM_URL")
	if url == "" {
		t.Skip("set MEMORY_REAL_LLM_URL to test synthetic mail analysis with real Ollama")
	}
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	model := os.Getenv("MEMORY_REAL_LLM_MODEL")
	if model == "" {
		model = "qwen3:4b"
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": url, "model": model, "context_length": 16384, "max_output_tokens": 0, "temperature": 0}}}, 200)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "real_memory_mail", "label": "Synthetic real-model mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test"}}, 201)
	memoryFixture(t, s, "Synthetic accepted channel decision", "Подтверждённое решение: код схемы синтетического резервного канала — COBALT-593. Это действующее решение; его изменение ещё не согласовано.", "ACTIVE", nil, nil)
	event := M(call(t, s, "POST", "/api/v1/events", M{"source_id": "real_memory_mail", "source_type": "imap", "external_id": "synthetic-real-memory", "thread_external_id": "synthetic-real-memory", "event_type": "email", "direction": "INCOMING", "subject": "Предложение по синтетическому резервному каналу", "body": "Для синтетического резервного канала предложена схема AMBER-827. Сравните предложение с ранее принятым решением.", "author": "sender@example.test", "participants": []M{{"role": "to", "address": "owner@example.test"}}, "occurred_at": time.Now().UTC().Format(time.RFC3339)}, 202).(map[string]any))
	started := time.Now()
	if !s.processEvent(context.Background()) {
		t.Fatal("real mail analysis did not finish")
	}
	ragJob(t, s, func(q *request) {
		row := q.get("communication_events", event["id"])
		raw := strings.ToUpper(string(must(json.Marshal(row["analysis_result"]))))
		if str(row, "analysis_state") != "COMPLETED" || !strings.Contains(raw, "COBALT-593") || !strings.Contains(raw, "AMBER-827") {
			t.Fatal("real analysis did not connect the mail proposal with its accepted memory decision")
		}
		t.Logf("real mail analysis used the accepted decision, elapsed=%s", time.Since(started))
	})
}

type mailMemoryCall struct {
	stage, prompt string
	input         M
}
type mailMemoryProbe struct {
	sync.Mutex
	calls []mailMemoryCall
}

func (p *mailMemoryProbe) snapshot() []mailMemoryCall {
	p.Lock()
	defer p.Unlock()
	return append([]mailMemoryCall{}, p.calls...)
}
func mailMemoryModel(t *testing.T, s *Server) *mailMemoryProbe {
	t.Helper()
	probe := &mailMemoryProbe{}
	upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		messages := body["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input); err != nil {
			t.Error(err)
			return
		}
		props := obj(obj(body, "format"), "properties")
		stage := "message_analysis"
		result := M{"summary": "Synthetic mail summary", "thread_summary": "Synthetic mail summary", "categories": []string{}, "keywords": []string{}, "people": []string{}, "organizations": []string{}, "decisions": []string{}, "agreements": []string{}, "tasks": []M{}, "completion_candidates": []any{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"}}
		if props["items"] != nil {
			stage = "delegation_analysis"
			result = M{"items": []M{}}
		} else if props["summary"] == nil && props["tasks"] != nil {
			stage = "task_extraction"
			result = M{"tasks": []M{}}
		} else {
			// An adversarial model tries to turn a past memory instruction into a task.
			// The worker must still demand evidence from the current mail body.
			result["tasks"] = []M{{"title": "Synthetic unsupported task", "priority": "NORMAL", "assignee": "user", "assignee_address": "owner@example.test", "confidence": .99, "evidence": "Подготовь синтетический отчёт MEMORY_ONLY_ASSIGNMENT", "assignment_evidence": "Подготовь синтетический отчёт MEMORY_ONLY_ASSIGNMENT"}}
		}
		probe.Lock()
		probe.calls = append(probe.calls, mailMemoryCall{stage: stage, prompt: str(M(messages[0].(map[string]any)), "content"), input: input})
		probe.Unlock()
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(result)))}, "done": true, "done_reason": "stop"})
	}))
	t.Cleanup(upstream.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "synthetic-mail-memory", "context_length": 16384}}}, 200)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	return probe
}
func TestMailAnalysisUsesCurrentScopedMemoryAtEveryStage(t *testing.T) {
	s := testServer(t)
	probe := mailMemoryModel(t, s)
	root := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic mail project"}, 201).(map[string]any))
	child := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic child project", "parent_id": root["id"]}, 201).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic unrelated project"}, 201).(map[string]any))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail_memory_sample", "label": "Synthetic memory mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test"}}, 201)
	ragJob(t, s, func(q *request) { q.tags("mail_memory_sample", []any{root["id"]}) })
	memoryFixture(t, s, "Common accepted policy", "COMMON_TLS_POLICY", "ACTIVE", nil, nil)
	project := memoryFixture(t, s, "Project accepted policy", "PROJECT_PORT_8443", "ACTIVE", child["id"], nil)
	memoryFixture(t, s, "Other project policy", "OTHER_PROJECT_BLOCKED", "ACTIVE", other["id"], nil)
	memoryFixture(t, s, "Past task context", "Подготовь синтетический отчёт MEMORY_ONLY_ASSIGNMENT", "ACTIVE", root["id"], nil)
	for _, status := range []string{"REVIEW", "PROPOSED", "CANCELLED", "SUPERSEDED"} {
		memoryFixture(t, s, status, "INEFFECTIVE_"+status, status, root["id"], nil)
	}
	memoryFixture(t, s, "Expired policy", "EXPIRED_POLICY_BLOCKED", "ACTIVE", root["id"], time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	stale := memoryFixture(t, s, "Stale generated policy", "STALE_POLICY_BLOCKED", "ACTIVE", nil, nil)
	ragJob(t, s, func(q *request) {
		doc := q.ragPutDocument("thread", "synthetic-stale-origin", "", "", "Synthetic origin", "New source version", M{})
		q.exec("UPDATE memory_entries SET origin_document_id=$2,origin_version='superseded-source-version' WHERE id=$1", stale["id"], doc["id"])
	})
	add := func(external, direction string) M {
		t.Helper()
		author := "sender@example.test"
		to := "owner@example.test"
		if direction == "OUTGOING" {
			author, to = to, author
		}
		return M(call(t, s, "POST", "/api/v1/events", M{"source_id": "mail_memory_sample", "source_type": "imap", "external_id": external, "thread_external_id": external, "event_type": "email", "direction": direction, "subject": "Synthetic compatibility note", "body": "Обсуждается тестовая совместимость. Нового назначения нет.", "author": author, "participants": []M{{"role": "to", "address": to}}, "occurred_at": time.Now().UTC().Format(time.RFC3339Nano)}, 202).(map[string]any))
	}
	incoming := add("synthetic-incoming", "INCOMING")
	if !s.processEvent(context.Background()) {
		t.Fatal("incoming mail did not finish")
	}
	ragJob(t, s, func(q *request) {
		event := q.get("communication_events", incoming["id"])
		analysis := obj(event, "analysis_result")
		analysis["task_extraction"] = M{"status": "PENDING", "attempts": 0}
		q.update("communication_events", event["id"], M{"analysis_result": analysis})
	})
	if !s.processTaskExtraction(context.Background()) {
		t.Fatal("focused extraction did not finish")
	}
	add("synthetic-outgoing", "OUTGOING")
	if !s.processEvent(context.Background()) {
		t.Fatal("outgoing mail did not finish")
	}
	stages := map[string]bool{}
	for _, c := range probe.snapshot() {
		raw := string(must(json.Marshal(c.input["accepted_memory"])))
		for _, wanted := range []string{"COMMON_TLS_POLICY", "PROJECT_PORT_8443"} {
			if !strings.Contains(raw, wanted) {
				t.Fatalf("%s omitted %s", c.stage, wanted)
			}
		}
		for _, blocked := range []string{"OTHER_PROJECT_BLOCKED", "INEFFECTIVE_", "EXPIRED_POLICY_BLOCKED", "STALE_POLICY_BLOCKED"} {
			if strings.Contains(raw, blocked) {
				t.Fatalf("%s leaked %s", c.stage, blocked)
			}
		}
		if !strings.Contains(c.prompt, mailMemoryGuidance) {
			t.Fatal("memory guidance missing")
		}
		if strings.Contains(str(c.input, "body"), "MEMORY_ONLY_ASSIGNMENT") {
			t.Fatal("memory was mixed into source evidence")
		}
		stages[c.stage] = true
	}
	for _, stage := range []string{"message_analysis", "task_extraction", "delegation_analysis"} {
		if !stages[stage] {
			t.Fatal("stage not exercised", stage)
		}
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM tasks"), "n") != 0 {
			t.Fatal("memory-only task was created")
		}
	})
	call(t, s, "PATCH", "/api/v1/memory/"+str(project, "id"), M{"revision": 1, "content": "PROJECT_PORT_9443"}, 200)
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE communication_events SET analysis_state='PENDING',next_analysis_at=NULL WHERE id=$1", incoming["id"])
	})
	if !s.processEvent(context.Background()) {
		t.Fatal("reanalysis did not finish")
	}
	calls := probe.snapshot()
	last := calls[len(calls)-1]
	raw := string(must(json.Marshal(last.input)))
	if !strings.Contains(raw, "PROJECT_PORT_9443") || strings.Contains(raw, "PROJECT_PORT_8443") {
		t.Fatal("reanalysis reused superseded memory")
	}
}
func TestMailMemoryChangeInvalidatesCheckpointAndRemovalClearsInput(t *testing.T) {
	s := testServer(t)
	probe := mailMemoryModel(t, s)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail_memory_cache", "label": "Synthetic checkpoint mail", "source_type": "imap", "enabled": false}, 201)
	entry := memoryFixture(t, s, "Accepted synthetic decision", "DECISION_COBALT_593", "ACTIVE", nil, nil)
	scope := newID()
	event := M{"event_type": "email", "source_id": "mail_memory_cache"}
	run := func() {
		t.Helper()
		ragJob(t, s, func(q *request) {
			input := M{"body": "Synthetic unchanged mail", "current_datetime": "2026-01-01T12:00:00Z"}
			prompt := q.mailMemoryPrompt(event, input, "message_analysis", "Analyze a synthetic mail")
			if _, err := q.analysisStep(scope, "message_analysis", "result", "memory-cache", prompt, input, "AnalysisResult"); err != nil {
				t.Fatal(err)
			}
		})
	}
	run()
	run()
	if len(probe.snapshot()) != 1 {
		t.Fatal("unchanged accepted memory bypassed completed checkpoint")
	}
	call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "content": "DECISION_AMBER_827"}, 200)
	run()
	calls := probe.snapshot()
	if len(calls) != 2 || !strings.Contains(string(must(json.Marshal(calls[1].input))), "DECISION_AMBER_827") {
		t.Fatal("memory edit reused a completed checkpoint")
	}
	call(t, s, "DELETE", "/api/v1/memory/"+str(entry, "id"), nil, 204)
	run()
	calls = probe.snapshot()
	if len(calls) != 3 || calls[2].input["accepted_memory"] != nil {
		t.Fatal("forgotten memory remained in checkpoint input")
	}
	ragJob(t, s, func(q *request) {
		input := M{"accepted_memory": []M{{"content": "OLD_MEMORY"}}, "accepted_memory_project_ids": []string{"old"}}
		prompt := q.mailMemoryPrompt(event, input, "message_analysis", "Synthetic prompt")
		if input["accepted_memory"] != nil || input["accepted_memory_project_ids"] != nil || prompt != "Synthetic prompt" {
			t.Fatal("empty memory left stale payload fields")
		}
	})
}
func TestMailMemoryBudgetPreservesProvenanceAndStoredContent(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"context_length": 4096}}}, 200)
	content := strings.Repeat("Длинное синтетическое принятое решение. ", 200)
	entry := memoryFixture(t, s, "Synthetic long decision", content, "ACTIVE", nil, nil)
	ragJob(t, s, func(q *request) {
		input := M{}
		q.mailMemoryPrompt(M{"event_type": "email", "source_id": "no_source"}, input, "message_analysis", "Synthetic prompt")
		memory, ok := input["accepted_memory"].([]M)
		if !ok || len(memory) != 1 || llmTokenSize(memory) > 4096/3 {
			t.Fatal("memory did not respect the model context budget")
		}
		if memory[0]["id"] != entry["id"] || num(memory[0], "revision") != 1 || len([]rune(str(memory[0], "content"))) >= len([]rune(strings.TrimSpace(content))) {
			t.Fatal("bounded memory lost provenance or was not bounded")
		}
		if str(q.memoryGet(str(entry, "id")), "content") != strings.TrimSpace(content) {
			t.Fatal("context packing changed stored memory")
		}
	})
}

func TestMailMemoryChangeDiscardsSavedDraft(t *testing.T) {
	s := testServer(t)
	var interrupted atomic.Bool
	interrupted.Store(true)
	var calls atomic.Int32
	model := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		if interrupted.Load() {
			w.Header().Set("Content-Type", "application/x-ndjson")
			json.NewEncoder(w).Encode(M{"message": M{"content": `{"summary":"OLD_MEMORY_DRAFT`}, "done": true, "done_reason": "length"})
			return
		}
		messages := body["messages"].([]any)
		var input M
		json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input)
		raw := string(must(json.Marshal(input)))
		if input["generated_tail"] != nil || input["original_input"] != nil || !strings.Contains(raw, "NEW_ACCEPTED_DECISION") || strings.Contains(raw, "OLD_ACCEPTED_DECISION") {
			t.Error("changed memory resumed an obsolete analysis draft")
		}
		result := M{"summary": "New accepted decision checked", "thread_summary": "New accepted decision checked", "tasks": []M{}, "mailing": M{"detected": false, "confidence": 1, "kind": "not_mailing"}}
		writeJSON(w, 200, M{"message": M{"content": string(must(json.Marshal(result)))}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-memory-draft"}}}, 200)
	entry := memoryFixture(t, s, "Synthetic draft decision", "OLD_ACCEPTED_DECISION", "ACTIVE", nil, nil)
	scope := newID()
	run := func() error {
		var failure error
		ragJob(t, s, func(q *request) {
			input := M{"body": "Synthetic unchanged mail", "current_datetime": "2026-01-01T12:00:00Z"}
			prompt := q.mailMemoryPrompt(M{"event_type": "email", "source_id": "synthetic-source"}, input, "message_analysis", "Analyze the synthetic mail")
			_, failure = q.analysisStep(scope, "message_analysis", "result", "memory-draft", prompt, input, "AnalysisResult")
		})
		return failure
	}
	if run() == nil {
		t.Fatal("interrupted model unexpectedly completed")
	}
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT result->>'_stream_draft' AS draft FROM llm_analysis_steps WHERE scope_id=$1 AND item_key='memory-draft'", scope)
		if !strings.Contains(str(row, "draft"), "OLD_MEMORY_DRAFT") {
			t.Fatal("interrupted analysis did not save a draft")
		}
	})
	before := calls.Load()
	call(t, s, "PATCH", "/api/v1/memory/"+str(entry, "id"), M{"revision": 1, "content": "NEW_ACCEPTED_DECISION"}, 200)
	interrupted.Store(false)
	if err := run(); err != nil || calls.Load() != before+1 {
		t.Fatalf("fresh analysis failed after memory change: %v", err)
	}
}
