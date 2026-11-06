package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fakeRAGEmbed(t *testing.T) *atomic.Int64 {
	t.Helper()
	calls := &atomic.Int64{}
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Input []string `json:"input"`
		}
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid embedding request")
			w.WriteHeader(400)
			return
		}
		data := []M{}
		// Deliberately return reversed results: the client must use index.
		for i := len(body.Input) - 1; i >= 0; i-- {
			v := make([]float32, ragDimensions)
			v[0] = 1
			if strings.Contains(body.Input[i], "cobalt") {
				v[1] = 1
			}
			data = append(data, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"data": data})
	}))
	t.Cleanup(remote.Close)
	t.Setenv("RAG_EMBEDDING_URL", remote.URL)
	return calls
}
func ragJob(t *testing.T, s *Server, fn func(*request)) {
	t.Helper()
	_, err := s.job(context.Background(), func(q *request) bool { fn(q); return true })
	if err != nil {
		t.Fatal(err)
	}
}
func TestRAGEmbeddingsAndChunking(t *testing.T) {
	calls := fakeRAGEmbed(t)
	v, err := ragEmbed(context.Background(), []string{"plain", "cobalt"}, false)
	if err != nil || len(v) != 2 || v[0][0] != 1 || v[1][1] == 0 || calls.Load() != 1 {
		t.Fatalf("embedding batch: %v", err)
	}
	text := strings.Repeat("Раздел с полезным содержимым.\n", 200)
	chunks := ragSplit(text)
	if len(chunks) < 2 {
		t.Fatal("not split")
	}
	end := 0
	for _, c := range chunks {
		if c.Start > end || c.End <= end || c.Text != string([]rune(text)[c.Start:c.End]) {
			t.Fatal("chunk gap or invalid offset")
		}
		end = c.End
	}
	if end != len([]rune(text)) {
		t.Fatal("truncated text")
	}
}
func TestRAGRejectsInvalidEmbeddings(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"data": []M{{"index": 0, "embedding": make([]float32, ragDimensions)}}})
	}))
	defer remote.Close()
	t.Setenv("RAG_EMBEDDING_URL", remote.URL)
	if _, err := ragEmbed(context.Background(), []string{"test"}, false); err == nil {
		t.Fatal("zero vector accepted")
	}
}

func TestRAGPreparedResultsScopeAndReindex(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		if !ragVectorAvailable(q) {
			t.Skip("pgvector required for semantic integration test")
		}
	})
	calls := fakeRAGEmbed(t)
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample project"}, 201).(map[string]any)
	call(t, s, "PUT", "/api/v1/external-task-sources/rag_sample", M{"label": "Sample source"}, 200)
	var threadID string
	ragJob(t, s, func(q *request) {
		q.tags("rag_sample", []any{project["id"]})
		row := q.insert("conversation_threads", M{"source_id": "rag_sample", "source_type": "external_tasks", "thread_external_id": "sample-thread", "title": "Example topic", "summary": "cobalt network design", "first_event_at": time.Now(), "last_event_at": time.Now()})
		threadID = str(row, "id")
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("not indexed")
	}
	if calls.Load() != 1 {
		t.Fatal("expected one embedding batch")
	}
	common := call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt", "project_ids": []any{}}, 200).(map[string]any)
	if len(common["items"].([]any)) != 0 {
		t.Fatal("project leaked into common space")
	}
	scoped := call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt", "project_ids": []any{project["id"]}}, 200).(map[string]any)
	if scoped["mode"] != "hybrid" || len(scoped["items"].([]any)) != 1 {
		t.Fatalf("scope/search: %v", scoped)
	}
	suggested := call(t, s, "POST", "/api/v1/rag/projects/suggest", M{"query": "cobalt"}, 200).(map[string]any)
	if len(suggested["items"].([]any)) != 1 || suggested["confirmed"] != false {
		t.Fatalf("project suggestion missing: %v", suggested)
	}
	filtered := call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt", "all_projects": true, "filters": M{"kind": "file"}}, 200).(map[string]any)
	if len(filtered["items"].([]any)) != 0 {
		t.Fatal("kind filter ignored")
	}
	doc := scoped["items"].([]any)[0].(map[string]any)
	call(t, s, "GET", "/api/v1/rag/documents/"+str(doc, "id"), nil, 404)
	call(t, s, "GET", "/api/v1/rag/documents/"+str(doc, "id")+"?project_ids="+str(project, "id"), nil, 200)
	count := calls.Load()
	s.processRAG(context.Background())
	if calls.Load() != count {
		t.Fatal("unchanged result embedded again")
	}
	ragJob(t, s, func(q *request) { q.update("conversation_threads", threadID, M{"summary": "New decision: amber"}) })
	s.processRAG(context.Background())
	ragJob(t, s, func(q *request) {
		if str(q.one("SELECT content FROM rag_documents WHERE origin_id=$1", threadID), "content") != "New decision: amber" {
			t.Fatal("new summary not indexed")
		}
	})
	// A newly changed assignment takes effect before rebuilding embeddings.
	ragJob(t, s, func(q *request) { q.tags("rag_sample", []any{}) })
	common = call(t, s, "POST", "/api/v1/rag/search", M{"query": "amber"}, 200).(map[string]any)
	if len(common["items"].([]any)) != 1 {
		t.Fatal("scope not updated")
	}
	ragJob(t, s, func(q *request) { q.exec("UPDATE communication_sources SET enabled=false WHERE id='rag_sample'") })
	common = call(t, s, "POST", "/api/v1/rag/search", M{"query": "amber", "all_projects": true}, 200).(map[string]any)
	if len(common["items"].([]any)) != 0 {
		t.Fatal("disabled source leaked")
	}
}

func TestRAGMemoryLifecycleAndForgetting(t *testing.T) {
	s := testServer(t)
	fakeRAGEmbed(t)
	created := call(t, s, "POST", "/api/v1/memory", M{"title": "Output preference", "content": "Use concise explanations", "kind": "preference"}, 201).(map[string]any)
	id := str(created, "id")
	edited := call(t, s, "PATCH", "/api/v1/memory/"+id, M{"revision": 1, "content": "Explain decisions with examples"}, 200).(map[string]any)
	if num(edited, "revision") != 2 {
		t.Fatal("missing revision")
	}
	call(t, s, "PATCH", "/api/v1/memory/"+id, M{"revision": 1, "content": "stale write"}, 409)
	detail := call(t, s, "GET", "/api/v1/memory/"+id, nil, 200).(map[string]any)
	if len(detail["history"].([]any)) != 1 {
		t.Fatal("history missing")
	}
	s.processRAG(context.Background())
	call(t, s, "DELETE", "/api/v1/memory/"+id, nil, 204)
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE kind='memory'"), "n") != 0 || num(q.one("SELECT count(*) AS n FROM memory_history"), "n") != 0 {
			t.Fatal("forgotten data retained")
		}
	})
	// Auto-generated memory is provisional and stays forgotten on reindex.
	call(t, s, "PUT", "/api/v1/external-task-sources/memory_sample", M{"label": "Sample"}, 200)
	var doc M
	ragJob(t, s, func(q *request) {
		doc = q.ragPutDocument("thread", "example-origin", "memory_sample", "", "Example", "Draft summary", M{})
		q.ragRememberAnalysis(doc)
	})
	page := call(t, s, "GET", "/api/v1/memory?status=REVIEW", nil, 200).(map[string]any)
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatal("expected unconfirmed summary")
	}
	call(t, s, "DELETE", "/api/v1/memory/"+str(items[0].(map[string]any), "id"), nil, 204)
	ragJob(t, s, func(q *request) {
		q.exec("DELETE FROM rag_documents WHERE id=$1", doc["id"])
		doc = q.ragPutDocument("thread", "example-origin", "memory_sample", "", "Example", "Draft summary", M{})
		q.ragRememberAnalysis(doc)
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 0 {
			t.Fatal("forgotten summary resurrected")
		}
	})
}

func TestRAGFoldersConfinementAndUnavailability(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	outside := t.TempDir()
	for path, text := range map[string]string{filepath.Join(root, "guide.md"): "# Example\nUseful project documentation", filepath.Join(root, ".env"): "SECRET=sample", filepath.Join(outside, "private.md"): "Must not be indexed"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	folder := call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Sample folder", "root": root}, 201).(map[string]any)
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("not scanned")
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE kind='file'"), "n") != 1 {
			t.Fatal("exclusions or confinement failed")
		}
	})
	if err := os.Rename(root, root+"-offline"); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root + "-offline")
	call(t, s, "POST", "/api/v1/rag/folders/"+str(folder, "id")+"/scan", nil, 200)
	s.processRAGFolder(context.Background())
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE kind='file'"), "n") != 1 {
			t.Fatal("offline folder treated as deleted")
		}
	})
	if err := os.Rename(root+"-offline", root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "guide.md")); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/rag/folders/"+str(folder, "id")+"/scan", nil, 200)
	s.processRAGFolder(context.Background())
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE kind='file'"), "n") != 0 {
			t.Fatal("deleted file retained")
		}
	})
}

func TestRAGMemoryCommandsAndChatScopes(t *testing.T) {
	s := testServer(t)
	p := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Example project"}, 201).(map[string]any)
	other := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Second project"}, 201).(map[string]any)
	common := call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Common question"}, 202).(map[string]any)
	call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Project question", "tag_ids": []any{p["id"]}}, 202)
	call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Other question", "tag_ids": []any{other["id"]}}, 202)
	for _, scope := range []string{"common", str(p, "id"), str(other, "id")} {
		rows := call(t, s, "GET", "/api/v1/chat/requests?scope="+scope, nil, 200).([]any)
		if len(rows) != 1 {
			t.Fatalf("wrong chat scope %s: %v", scope, rows)
		}
	}
	ragJob(t, s, func(q *request) {
		result, ok := q.rememberChatCommand(M{"query": "Запомни: Use the sample protocol", "tag_ids": []any{p["id"]}})
		if !ok || len(result["references"].([]M)) != 1 {
			t.Fatal("command not saved")
		}
		if len(q.ragActiveMemory([]string{str(other, "id")}, false)) != 0 {
			t.Fatal("project memory leaked")
		}
		if len(q.ragActiveMemory([]string{str(p, "id")}, false)) != 1 {
			t.Fatal("project memory missing")
		}
		q.rememberChatCommand(M{"query": "Запомни для всех проектов: Use concise explanations"})
		if len(q.ragActiveMemory([]string{str(other, "id")}, false)) != 1 {
			t.Fatal("common preference missing")
		}
		result, ok = q.rememberChatCommand(M{"query": "Запомни для всех пространств: Use synthetic identifiers", "tag_ids": []any{p["id"]}})
		if !ok || len(result["references"].([]M)) != 1 || len(q.ragActiveMemory([]string{str(other, "id")}, false)) != 2 {
			t.Fatal("renamed command must save common memory, including when a space is selected")
		}
		history := M{"history": []any{map[string]any{"role": "user", "content": "Common question"}}}
		q.discardInvalidChatHistory(history)
		if len(history["history"].([]any)) != 0 {
			t.Fatal("obsolete client history reused")
		}
		if boolean(q.get("chat_requests", common["id"]), "context_valid") {
			t.Fatal("obsolete context not invalidated")
		}
	})
}

func TestRAGFallbackAndStaleMemory(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	call(t, s, "PUT", "/api/v1/external-task-sources/fallback_sample", M{"label": "Sample"}, 200)
	var doc M
	ragJob(t, s, func(q *request) {
		doc = q.ragPutDocument("thread", "fallback-origin", "fallback_sample", "", "Sample", "cobalt protocol", M{})
	})
	s.processRAG(context.Background())
	result := call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt"}, 200).(map[string]any)
	if result["mode"] != "lexical" || len(result["items"].([]any)) != 1 || result["degraded_reason"] == "" {
		t.Fatalf("fallback failed: %v", result)
	}
	var id string
	ragJob(t, s, func(q *request) {
		id = str(q.one("SELECT id FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "id")
	})
	call(t, s, "PATCH", "/api/v1/memory/"+id, M{"revision": 1, "status": "ACTIVE"}, 200)
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("thread", "fallback-origin", "fallback_sample", "", "Sample", "amber protocol", M{})
		q.ragReconcile()
		if len(q.ragActiveMemory(nil, false)) != 0 {
			t.Fatal("stale memory injected")
		}
	})
	detail := call(t, s, "GET", "/api/v1/memory/"+id, nil, 200).(map[string]any)
	if detail["status"] != "REVIEW" || num(detail, "revision") != 3 || len(detail["history"].([]any)) != 2 {
		t.Fatalf("stale memory lifecycle: %v", detail)
	}
	call(t, s, "PATCH", "/api/v1/memory/"+id, M{"revision": 2, "status": "ACTIVE"}, 409)
}

func TestRAGRealEmbeddingSmoke(t *testing.T) {
	endpoint := os.Getenv("RAG_SMOKE_URL")
	if endpoint == "" {
		t.Skip("set RAG_SMOKE_URL to test the installed model")
	}
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", endpoint)
	call(t, s, "PUT", "/api/v1/external-task-sources/smoke_sample", M{"label": "Sample"}, 200)
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("thread", "sample-network", "smoke_sample", "", "Remote access", "Для удалённого доступа к внутренней сети настройте VPN и введите код подтверждения.", M{})
		q.ragPutDocument("thread", "sample-recipe", "smoke_sample", "", "Recipe", "Смешайте муку с водой и испеките хлеб.", M{})
	})
	s.processRAG(context.Background())
	s.processRAG(context.Background())
	result := call(t, s, "POST", "/api/v1/rag/search", M{"query": "Как подключиться к корпоративной сети из дома?"}, 200).(map[string]any)
	items := result["items"].([]any)
	if result["mode"] != "hybrid" || len(items) == 0 || items[0].(map[string]any)["origin_id"] != "sample-network" {
		t.Fatalf("real semantic retrieval failed: %v", result)
	}
}

func TestRAGRealEmbeddingLongDocument(t *testing.T) {
	endpoint := os.Getenv("RAG_SMOKE_URL")
	if endpoint == "" || os.Getenv("RAG_EMBEDDING_MANAGED_URL") == "" {
		t.Skip("set RAG_SMOKE_URL and managed service credentials to test the installed CPU model")
	}
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", endpoint)
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("file", "synthetic-network", "", "", "Remote access", "Для удалённого доступа к внутренней сети настройте VPN и введите код подтверждения.", M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("short document was not indexed")
	}
	ragJob(t, s, func(q *request) {
		text := strings.Repeat("Настройте защищённый доступ к внутренней сети. Проверьте сертификат, подключение и права пользователя. ", 290)
		q.ragPutDocument("file", "synthetic-network-manual", "", "", "Synthetic network manual", text, M{})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	done := make(chan struct{})
	var worked bool
	started := time.Now()
	go func() { worked = s.processRAG(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		state, err := ragManaged(ctx, "GET", "/status")
		if err == nil && num(state, "active_requests") > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	queryStarted := time.Now()
	result := call(t, s, "POST", "/api/v1/rag/search", M{"query": "Как подключиться к корпоративной сети из дома?"}, 200).(map[string]any)
	queryDuration := time.Since(queryStarted)
	items := result["items"].([]any)
	if result["mode"] != "hybrid" || len(items) == 0 || items[0].(map[string]any)["origin_id"] != "synthetic-network" {
		t.Fatal("semantic search failed during indexing")
	}
	<-done
	if !worked {
		t.Fatal("long document was not indexed")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT state,error FROM rag_documents WHERE origin_id='synthetic-network-manual'")
		chunks := q.one("SELECT count(*) AS total,count(*) FILTER(WHERE embedding IS NOT NULL) AS embedded FROM rag_chunks c JOIN rag_documents d ON d.id=c.document_id WHERE d.origin_id='synthetic-network-manual'")
		if str(doc, "state") != "READY" || num(chunks, "total") <= 16 || num(chunks, "embedded") != num(chunks, "total") {
			t.Fatalf("long document incomplete: state=%s chunks=%v", str(doc, "state"), chunks)
		}
		t.Logf("long document READY: chunks=%v, total=%s, interactive search=%s", chunks["total"], time.Since(started), queryDuration)
	})
}

func TestRAGStandardPostgresCosineSearch(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		first := q.ragPutDocument("file", "synthetic-exact", "", "", "Exact direction", "Synthetic documentation", M{})
		second := q.ragPutDocument("file", "synthetic-other", "", "", "Other direction", "Other synthetic documentation", M{})
		vector := make([]float32, 768)
		vector[0] = 1
		other := make([]float32, 768)
		other[1] = 1
		for _, item := range []struct {
			id any
			v  []float32
		}{{first["id"], vector}, {second["id"], other}} {
			q.exec("INSERT INTO rag_chunks(document_id,ordinal,start_offset,end_offset,content,version,embedding,profile) VALUES($1,0,0,8,'Synthetic','v1',$2,'sample-profile')", item.id, item.v)
		}
		fields := "d.id,c.content"
		from := " FROM rag_chunks c JOIN rag_documents d ON d.id=c.document_id WHERE cardinality($1::text[])>=0 AND length($2)>=0 AND $3::jsonb IS NOT NULL"
		rows := q.ragSemanticCandidates(fields, from, []any{[]string{}, "query", `{}`}, vector, "sample-profile", false)
		if len(rows) != 2 || rows[0]["id"] != first["id"] {
			t.Fatal("standard PostgreSQL cosine ranking failed", rows)
		}
		rows = q.ragSemanticCandidates(fields, from, []any{[]string{}, "query", `{}`}, vector, "another-profile", false)
		if len(rows) != 0 {
			t.Fatal("incompatible model profile mixed into search")
		}
	})
}
