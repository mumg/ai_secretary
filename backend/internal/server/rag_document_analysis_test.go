package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFolderKnowledgeCommitsBeforeEmbeddingFailure(t *testing.T) {
	s := testServer(t)
	brokenEmbedding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	t.Cleanup(brokenEmbedding.Close)
	t.Setenv("RAG_EMBEDDING_URL", brokenEmbedding.URL)
	root := t.TempDir()
	check(os.WriteFile(filepath.Join(root, "guide.md"), []byte("Демонстрационный регламент."), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_embedding_demo", "label": "Демонстрационный регламент", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Обычный документ"}
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобран регламент", "notes": []M{{"key": "rule", "title": "Регламент", "content": input["content"], "evidence": knowledgeTestEvidence(input, str(input, "content"))}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) || !s.processRAG(context.Background()) {
		t.Fatal("Document pipeline did not run")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_embedding_demo'")
		if doc["state"] != "FAILED" || obj(obj(doc, "metadata"), "knowledge_analysis")["memory_status"] != "saved" {
			t.Fatal("Embedding failure rolled back completed document analysis", doc["state"], doc["metadata"])
		}
		entry := q.one("SELECT * FROM memory_entries WHERE origin_document_id=$1", doc["id"])
		if entry["status"] != "ACTIVE" || entry["origin_version"] != doc["version"] {
			t.Fatal("Committed memory is unavailable after embedding failure", entry)
		}
	})
}

func TestFolderKnowledgeSelectsSkillsAndUpdatesSourceOwnedMemory(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte("systems: DEMO_A"), 0600))
	check(os.WriteFile(filepath.Join(root, "guide.md"), []byte("Регламент: сохранять журнал."), 0600))
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-architecture"), "references/rules.md": []byte("Preserve source IDs.")}), "", 201)
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_demo", "label": "Демонстрационные материалы", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201).(map[string]any))
	folderID := str(obj(created, "folder"), "id")
	var modelCalls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		modelCalls.Add(1)
		if input["skills"] != nil {
			ids := []string{}
			if strings.HasPrefix(str(input, "content"), "systems:") {
				ids = append(ids, "synthetic-architecture")
			}
			return M{"skill_ids": ids, "reason": "Выбор по содержимому"}
		}
		inventory := workflowRecords(input["inventory"])
		if len(inventory) > 0 && len(workflowRecords(input["resources"])) == 0 {
			return M{"action": "read", "resource_ids": []string{str(inventory[0], "id")}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		evidence := knowledgeTestEvidence(input, str(input, "content"))
		if loaded := workflowRecords(input["resources"]); len(loaded) > 0 {
			source := obj(loaded[0], "evidence_source")
			evidence = append(evidence, M{"source_id": source["source_id"], "version": source["version"], "start_line": 1, "end_line": 1, "start_column": 0, "end_column": 0})
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобран документ", "notes": []M{{"key": "source-fact", "title": "Демонстрационный факт", "content": input["content"], "evidence": evidence}}, "limitations": []string{"Покрытие: текущий файл"}}
	})
	scan := func() {
		ragJob(t, s, func(q *request) { q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folderID) })
		if !s.processRAGFolder(context.Background()) {
			t.Fatal("folder not scanned")
		}
		ragJob(t, s, func(q *request) {
			for _, doc := range q.rows("SELECT * FROM rag_documents WHERE folder_id=$1 ORDER BY title", folderID) {
				q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
			}
		})
	}
	scan()
	var memoryID string
	ragJob(t, s, func(q *request) {
		if count := num(q.one("SELECT count(*) AS n FROM memory_entries"), "n"); count != 2 {
			t.Fatal("Expected one source-owned memory entry per document", count)
		}
		doc := q.one("SELECT * FROM rag_documents WHERE folder_id=$1 AND title='model.yaml'", folderID)
		analysis := obj(obj(doc, "metadata"), "knowledge_analysis")
		if strings.Join(stringsArray(analysis["skill_ids"]), ",") != "synthetic-architecture" {
			t.Fatal("Skill not selected", analysis)
		}
		provenance := workflowRecords(analysis["evidence"])
		if len(provenance) != 1 || len(workflowRecords(provenance[0]["evidence"])) != 2 {
			t.Fatal("document and resource provenance not saved", analysis)
		}
		if !strings.Contains(str(q.one("SELECT content FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "content"), "Справочник") {
			t.Fatal("schema evidence was not labeled separately in memory")
		}
		memoryID = str(q.one("SELECT * FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "id")
	})
	before := modelCalls.Load()
	scan()
	if modelCalls.Load() != before {
		t.Fatal("Unchanged files were analyzed again")
	}
	// A new raw version invalidates old knowledge even before LLM completion.
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE folder_id=$1 AND title='model.yaml'", folderID)
		q.ragPutDocument("file", str(doc, "origin_id"), str(doc, "source_id"), folderID, str(doc, "title"), "systems: DEMO_B", obj(doc, "metadata"))
		if rows := q.ragActiveMemory(nil, false); len(rows) != 1 || rows[0]["id"] == memoryID {
			t.Fatal("Stale file knowledge remained active", rows)
		}
	})
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte("systems: DEMO_B"), 0600))
	scan()
	ragJob(t, s, func(q *request) {
		entry := q.one("SELECT * FROM memory_entries WHERE id=$1", memoryID)
		if !strings.Contains(str(entry, "content"), "DEMO_B") || strings.Contains(str(entry, "content"), "DEMO_A") || num(entry, "revision") < 2 {
			t.Fatal("Knowledge was not replaced with revision history", entry)
		}
		if num(q.one("SELECT count(*) AS n FROM memory_history WHERE entry_id=$1", memoryID), "n") != 1 {
			t.Fatal("Missing memory history")
		}
		q.memoryForgetEntry(entry)
	})
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte("systems: DEMO_C"), 0600))
	scan()
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 1 {
			t.Fatal("Forgotten generated memory was recreated")
		}
	})
	ragJob(t, s, func(q *request) {
		entry := q.one("SELECT * FROM memory_entries LIMIT 1")
		q.exec("UPDATE memory_entries SET edited=true,content='Ручное уточнение' WHERE id=$1", entry["id"])
	})
	check(os.WriteFile(filepath.Join(root, "guide.md"), []byte("Регламент изменён."), 0600))
	scan()
	ragJob(t, s, func(q *request) {
		if got := str(q.one("SELECT content FROM memory_entries LIMIT 1"), "content"); got != "Ручное уточнение" {
			t.Fatal("User-edited memory overwritten", got)
		}
	})
	check(os.Remove(filepath.Join(root, "guide.md")))
	scan()
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 0 {
			t.Fatal("Removed file retained generated knowledge")
		}
	})
}

func TestFolderKnowledgeRepeatedResourceReadsStillSaveMemory(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	const content = "systems: SYNTHETIC_A"
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte(content), 0600))
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-architecture"), "references/rules.md": []byte("Preserve source IDs.")}), "", 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_repeated_reads", "label": "Synthetic architecture", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var turns atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{"synthetic-architecture"}, "reason": "Architecture document"}
		}
		inventory := workflowRecords(input["inventory"])
		id := str(inventory[0], "id")
		turn := turns.Add(1)
		if turn <= 2 {
			// A duplicate in one response, followed by a repeated read next turn.
			return M{"action": "read", "resource_ids": []string{id, id}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		loaded := workflowRecords(input["resources"])
		if len(loaded) != 1 || str(loaded[0], "id") != id || str(loaded[0], "text") == "" {
			t.Error("Repeated read lost or duplicated resource content")
		}
		if len(stringsArray(obj(input, "resource_read_status")["already_loaded_ids"])) != 1 {
			t.Error("Model was not informed that the resource is already available")
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Architecture analyzed", "notes": []M{{"key": "system", "title": "Synthetic system", "content": content, "evidence": knowledgeTestEvidence(input, content)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_repeated_reads'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		entry := q.one("SELECT * FROM memory_entries WHERE origin_document_id=$1", doc["id"])
		if entry["status"] != "ACTIVE" || !strings.Contains(str(entry, "content"), content) || turns.Load() != 3 {
			t.Fatal("Repeated skill reads prevented saving source-linked memory")
		}
	})
}

func TestFolderKnowledgeRepairsEvidenceBeforeSavingMemory(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	const content = "Регламент: хранить журнал изменений."
	check(os.WriteFile(filepath.Join(root, "guide.md"), []byte(content), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_evidence_repair", "label": "Synthetic rules", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var turns atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "General document"}
		}
		quote := "Следует сохранять историю."
		if turns.Add(1) > 1 {
			feedback := obj(input, "validation_feedback")
			if str(feedback, "error") == "" || obj(feedback, "previous_result")["notes"] == nil {
				t.Error("Evidence repair lacks the rejected response and validation error")
			}
			quote = content
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Rules analyzed", "notes": []M{{"key": "rule", "title": "Правило", "content": "Хранить журнал изменений.", "evidence": knowledgeTestEvidence(input, quote)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_evidence_repair'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		entry := q.one("SELECT * FROM memory_entries WHERE origin_document_id=$1", doc["id"])
		if turns.Load() != 2 || entry["status"] != "ACTIVE" || !strings.Contains(str(entry, "content"), content) || strings.Contains(str(entry, "content"), "Следует сохранять историю.") {
			t.Fatal("Memory was not saved with repaired literal evidence")
		}
	})
}

func TestFolderKnowledgeRequiresLiteralEvidenceAndExplicitStructuredOptIn(t *testing.T) {
	for _, name := range []string{"model.yaml", "MODEL.YML", "schema.json"} {
		if ragFolderIndexedFile(name, M{}) || !ragFolderIndexedFile(name, M{"analyze_documents": true}) {
			t.Fatal("Invalid structured document opt-in", name)
		}
	}
	for _, name := range []string{"run.sh", "main.go", "package-lock.json", "pnpm-lock.yaml"} {
		if ragFolderIndexedFile(name, M{"analyze_documents": true}) {
			t.Fatal("Analysis enabled unrelated code/noise", name)
		}
	}
	_, issues := resolveKnowledgeEvidence(M{"notes": []M{{"key": "a", "title": "Факт", "content": "Неизвестное утверждение", "evidence": []string{"Придуманная цитата"}}}}, map[string]M{"document": knowledgeEvidenceSource("document", "v1", "source.txt", "Известный текст")})
	if len(issues) == 0 {
		t.Fatal("Generated quote accepted instead of a source reference")
	}
}

// Return a real line reference for a literal fixture; invalid quotes exercise
// the production reference-repair path using an out-of-range line.
func knowledgeTestEvidence(input M, quote string) []M {
	source := obj(input, "document_source")
	content := str(input, "content")
	start, end := int(num(source, "line_count"))+1, int(num(source, "line_count"))+1
	if offset := strings.Index(content, quote); offset >= 0 {
		start = strings.Count(content[:offset], "\n") + 1
		end = start + strings.Count(quote, "\n")
	}
	return []M{{"source_id": "document", "version": source["version"], "start_line": start, "end_line": end, "start_column": 0, "end_column": 0}}
}

func TestDocumentKnowledgeElementsSkipTechnologyAndReferences(t *testing.T) {
	model := `system:
  - id: DEMO.core   # main
    name: "core"
    tech:
      - id: '0d407c21-921c-45de-87c1-3d3c80ea8ac8'
        name: 'GitLab'
    dependencies:
      - id: DEMO.db
        desc: storage
  - id: "DEMO.db"
    kind: db
    name: database
  - id: ''
    name: 'S3'
`
	got := strings.Join(documentKnowledgeElements("model-ARCHOPS.yaml", model), ",")
	if got != "DEMO.core,DEMO.db" {
		t.Fatal("unexpected elements", got)
	}
	if documentKnowledgeElements("notes.md", model) != nil {
		t.Fatal("non-YAML documents have no element list")
	}
}

func TestFolderKnowledgeAnalyzesLargeModelInCoveredPortions(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	var yaml strings.Builder
	yaml.WriteString("containers:\n")
	ids := []string{}
	for i := 1; i <= 23; i++ {
		id := fmt.Sprintf("DEMO.adapter%02d", i)
		ids = append(ids, id)
		fmt.Fprintf(&yaml, "  - id: %s\n    name: adapter-%02d\n    tech:\n      - name: Go\n        version: \"1.%d\"\n", id, i, i)
	}
	check(os.WriteFile(filepath.Join(root, "demo-sys-ARCHOPS.yaml"), []byte(yaml.String()), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_portions", "label": "Synthetic architecture", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var passes atomic.Int64
	dropped := "DEMO.adapter07"
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Architecture model"}
		}
		passes.Add(1)
		focus := obj(input, "focus")
		if focus == nil {
			t.Error("A large model was analyzed without a focus")
			return M{"action": "finish", "resource_ids": []string{}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		notes := []M{}
		if num(focus, "pass") == 1 {
			notes = append(notes, M{"key": "overview", "title": "Обзор", "content": "Набор адаптеров", "evidence": knowledgeTestEvidence(input, "containers:")})
		} else if len(stringsArray(focus["covered_note_keys"])) == 0 {
			t.Error("Later passes do not see already saved cards")
		}
		for _, id := range stringsArray(focus["element_ids"]) {
			if id == dropped && focus["reason"] == nil {
				continue // the model forgets one element; the repair pass asks again
			}
			notes = append(notes, M{"key": id, "title": "Контейнер " + id, "content": id + " использует Go", "evidence": knowledgeTestEvidence(input, "  - id: "+id)})
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобрана часть модели", "notes": notes, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_portions'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		doc = q.one("SELECT * FROM rag_documents WHERE id=$1", doc["id"])
		analysis := obj(obj(doc, "metadata"), "knowledge_analysis")
		// 23 elements: three portions of up to ten, then one repair pass.
		if passes.Load() != 4 || num(analysis, "passes") != 3 || num(analysis, "elements") != 23 || analysis["uncovered_elements"] != nil {
			t.Fatal("Large model was not analyzed in covered portions", passes.Load(), analysis)
		}
		content := str(q.one("SELECT content FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "content")
		for _, id := range ids {
			if !strings.Contains(content, id) {
				t.Fatal("Element missing from memory", id)
			}
		}
	})
}
