package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Разобран регламент", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "rule", "title": "Регламент", "content": input["content"], "evidence": knowledgeTestEvidence(input, str(input, "content"))}}, "limitations": []string{}}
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
			return M{"objects": []M{}, "references": []M{}, "action": "read", "resource_ids": []string{str(inventory[0], "id")}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		evidence := knowledgeTestEvidence(input, str(input, "content"))
		if loaded := workflowRecords(input["resources"]); len(loaded) > 0 {
			source := obj(loaded[0], "evidence_source")
			evidence = append(evidence, M{"source_id": source["source_id"], "version": source["version"], "start_line": 1, "end_line": 1, "start_column": 0, "end_column": 0})
		}
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Разобран документ", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "source-fact", "title": "Демонстрационный факт", "content": input["content"], "evidence": evidence}}, "limitations": []string{"Покрытие: текущий файл"}}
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
			return M{"objects": []M{}, "references": []M{}, "action": "read", "resource_ids": []string{id, id}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		loaded := workflowRecords(input["resources"])
		if len(loaded) != 1 || str(loaded[0], "id") != id || str(loaded[0], "text") == "" {
			t.Error("Repeated read lost or duplicated resource content")
		}
		if len(stringsArray(obj(input, "resource_read_status")["already_loaded_ids"])) != 1 {
			t.Error("Model was not informed that the resource is already available")
		}
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Architecture analyzed", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "system", "title": "Synthetic system", "content": content, "evidence": knowledgeTestEvidence(input, content)}}, "limitations": []string{}}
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
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Rules analyzed", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "rule", "title": "Правило", "content": "Хранить журнал изменений.", "evidence": knowledgeTestEvidence(input, quote)}}, "limitations": []string{}}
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
	_, issues := resolveKnowledgeEvidence(M{"notes": []M{{"object_id": "", "aspects": []string{}, "key": "a", "title": "Факт", "content": "Неизвестное утверждение", "evidence": []string{"Придуманная цитата"}}}}, map[string]M{"document": knowledgeEvidenceSource("document", "v1", "source.txt", "Известный текст")})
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
	var calls atomic.Int64
	dropped := "DEMO.adapter07"
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Architecture model"}
		}
		calls.Add(1)
		focus := obj(input, "focus")
		if len(focus) == 0 {
			// The first answer lists the objects; the server, not a format
			// rule, then asks for their cards in portions.
			objects := []M{}
			for _, id := range ids {
				line := knowledgeTestEvidence(input, "  - id: "+id)[0]
				objects = append(objects, M{"id": id, "name": strings.TrimPrefix(id, "DEMO."), "level": "контейнер", "start_line": line["start_line"], "end_line": line["end_line"]})
			}
			objects = append(objects, M{"id": "DEMO.invented", "name": "", "level": "контейнер", "start_line": 1, "end_line": 1})
			return M{"action": "finish", "resource_ids": []string{}, "summary": "Набор адаптеров", "objects": objects, "references": []M{},
				"notes": []M{{"object_id": "", "aspects": []string{}, "key": "overview", "title": "Обзор", "content": "Набор адаптеров", "evidence": knowledgeTestEvidence(input, "containers:")}}, "limitations": []string{}}
		}
		if len(stringsArray(focus["covered_note_keys"])) == 0 {
			t.Error("Later passes do not see already saved cards")
		}
		notes := []M{}
		for _, id := range stringsArray(focus["element_ids"]) {
			if id == dropped && focus["reason"] == nil {
				continue // the model forgets one object; the repair pass asks again
			}
			notes = append(notes, M{"object_id": "", "aspects": []string{}, "key": id, "title": "Контейнер " + id, "content": id + " использует Go", "evidence": knowledgeTestEvidence(input, "  - id: "+id)})
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобрана часть модели", "notes": notes, "objects": []M{}, "references": []M{}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_portions'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		doc = q.one("SELECT * FROM rag_documents WHERE id=$1", doc["id"])
		analysis := obj(obj(doc, "metadata"), "knowledge_analysis")
		// Overview with 23 objects, three portions of up to ten, one repair pass.
		if calls.Load() != 5 || num(analysis, "passes") != 5 || num(analysis, "elements") != 23 || analysis["uncovered_elements"] != nil {
			t.Fatal("Large model was not analyzed in covered portions", calls.Load(), analysis)
		}
		if len(stringsArray(analysis["rejected_links"])) != 1 {
			t.Fatal("An object without its ID in the cited lines was accepted", analysis["rejected_links"])
		}
		content := str(q.one("SELECT content FROM memory_entries WHERE origin_document_id=$1", doc["id"]), "content")
		for _, id := range ids {
			if !strings.Contains(content, "Контейнер "+id) {
				t.Fatal("Element card missing from memory", id)
			}
		}
	})
}

// knowledgeTestLinks reads the synthetic "id:/owner:/uses:" lines the way a
// skill would describe them to the model.
func knowledgeTestLinks(input M) ([]M, []M) {
	objects, references := []M{}, []M{}
	current := ""
	for i, line := range strings.Split(str(input, "content"), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.TrimSpace(value)
		if !ok || value == "" {
			continue
		}
		switch key {
		case "id":
			current = value
			objects = append(objects, M{"id": value, "name": "Объект " + value, "level": map[bool]string{true: "продукт", false: "система"}[strings.HasPrefix(value, "P")], "start_line": i + 1, "end_line": i + 1})
		case "owner":
			references = append(references, M{"from": current, "to": value, "relation": "part_of", "kind": "owner", "start_line": i + 1, "end_line": i + 1})
		case "tech":
			continue
		case "uses":
			references = append(references, M{"from": current, "to": value, "relation": "related", "kind": "uses", "start_line": i + 1, "end_line": i + 1})
		}
	}
	return objects, references
}

func TestFolderKnowledgeLinksOwnersAcrossFilesInAnyOrder(t *testing.T) {
	var embeddings atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &embeddings)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	root := t.TempDir()
	check(os.MkdirAll(filepath.Join(root, "systems"), 0700))
	check(os.WriteFile(filepath.Join(root, "product.yaml"), []byte("id: P1\nname: Demo product\n"), 0600))
	// The subsystem file sorts before the system that links it to the product.
	check(os.WriteFile(filepath.Join(root, "systems", "a-sub.yaml"), []byte("id: S1.sub\nowner: S1\nuses: X9\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "b-sys.yaml"), []byte("id: S1\nowner: P1\n"), 0600))
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_links", "label": "Synthetic links", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201).(map[string]any))
	folderID := str(obj(created, "folder"), "id")
	order := []string{}
	var linked atomic.Value
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Synthetic"}
		}
		order = append(order, str(input, "title"))
		if str(input, "title") == "systems/a-sub.yaml" && input["linked_objects"] != nil {
			linked.Store(fmt.Sprint(input["linked_objects"]))
		}
		objects, references := knowledgeTestLinks(input)
		first := strings.Split(str(input, "content"), "\n")[0]
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобран файл", "objects": objects, "references": references,
			"notes": []M{{"object_id": "", "aspects": []string{}, "key": first, "title": "Карточка " + first, "content": first, "evidence": knowledgeTestEvidence(input, first)}}, "limitations": []string{}}
	})
	drain := func() {
		for i := 0; i < 40 && s.processRAG(context.Background()); i++ {
		}
	}
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	drain()
	memory := func(title string) string {
		var content string
		ragJob(t, s, func(q *request) {
			content = str(q.one("SELECT m.content FROM memory_entries m JOIN rag_documents d ON d.id=m.origin_document_id WHERE d.title=$1", title), "content")
		})
		return content
	}
	// Level order puts the product first; the subsystem waits once for the
	// system of its own level and is analyzed again after it.
	if strings.Join(order, ",") != "product.yaml,systems/a-sub.yaml,systems/b-sys.yaml,systems/a-sub.yaml" {
		t.Fatal("Unexpected analysis order", order)
	}
	sub := memory("systems/a-sub.yaml")
	if !strings.Contains(sub, "S1.sub «Объект S1.sub» (система); входит в: S1 «Объект S1» (система) → P1 «Объект P1» (продукт); связан с: X9") {
		t.Fatal("Subsystem record has no ownership chain to the product", sub)
	}
	if v, _ := linked.Load().(string); !strings.Contains(v, "S1") {
		t.Fatal("Second analysis did not get the owner as context", v)
	}
	ragJob(t, s, func(q *request) {
		if n := num(q.one("SELECT count(*) AS n FROM memory_entries WHERE content LIKE '%P1%'"), "n"); n != 3 {
			t.Fatal("Search by the product ID does not find every part of it", n)
		}
		for _, doc := range q.rows("SELECT state,metadata FROM rag_documents WHERE folder_id=$1", folderID) {
			if doc["state"] != "READY" || obj(doc, "metadata")["knowledge_deferred"] != nil || obj(obj(doc, "metadata"), "knowledge_refresh")["pending"] == true {
				t.Fatal("Document left waiting", doc)
			}
		}
	})
	// Moving the system to another product refreshes only its dependents.
	order = nil
	check(os.WriteFile(filepath.Join(root, "product2.yaml"), []byte("id: P2\nname: Other product\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "b-sys.yaml"), []byte("id: S1\nowner: P2\n"), 0600))
	ragJob(t, s, func(q *request) { q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folderID) })
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not rescanned")
	}
	drain()
	if strings.Join(order, ",") != "product2.yaml,systems/b-sys.yaml,systems/a-sub.yaml" {
		t.Fatal("Owner change did not requeue exactly its dependents", order)
	}
	if sub := memory("systems/a-sub.yaml"); !strings.Contains(sub, "→ P2 «Объект P2» (продукт)") {
		t.Fatal("Dependent record kept the old chain", sub)
	}
	// Deleting the owner marks the chain unresolved instead of keeping it.
	order = nil
	check(os.Remove(filepath.Join(root, "systems", "b-sys.yaml")))
	ragJob(t, s, func(q *request) { q.exec("UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folderID) })
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not rescanned")
	}
	drain()
	if sub := memory("systems/a-sub.yaml"); !strings.Contains(sub, "входит в: S1 — не найден") {
		t.Fatal("Deleted owner still appears resolved", order, sub)
	}
}

// An answer with more cards than fit into one response keeps the cards that
// fit; the remaining objects are asked for in a focused pass instead of the
// whole document being rejected.
func TestFolderKnowledgeOverflowContinuesInPortions(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	ids := []string{"DEMO.a", "DEMO.b", "DEMO.c", "DEMO.d", "DEMO.e", "DEMO.f", "DEMO.g", "DEMO.h", "DEMO.i", "DEMO.j"}
	check(os.WriteFile(filepath.Join(root, "demo-sys.yaml"), []byte("id: "+strings.Join(ids, "\nid: ")+"\n"), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_overflow", "label": "Synthetic overflow", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var focused atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Synthetic"}
		}
		card := func(id string) M {
			return M{"object_id": id, "aspects": []string{}, "key": id, "title": "Объект " + id, "content": id + " " + knowledgeTestProse(330), "evidence": knowledgeTestEvidence(input, "id: "+id)}
		}
		if focus := obj(input, "focus"); len(focus) > 0 {
			focused.Add(1)
			notes := []M{}
			for _, id := range stringsArray(focus["element_ids"]) {
				notes = append(notes, card(id))
			}
			return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Порция", "notes": notes, "limitations": []string{}}
		}
		objects, notes := []M{}, []M{}
		for i, id := range ids {
			objects = append(objects, M{"id": id, "name": id, "level": "контейнер", "start_line": i + 1, "end_line": i + 1})
			notes = append(notes, card(id))
		}
		return M{"objects": objects, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Десять объектов", "notes": notes, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_overflow'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]), "metadata"), "knowledge_analysis")
		if analysis["memory_status"] != "saved" || num(analysis, "notes") != 10 || analysis["uncovered_elements"] != nil || focused.Load() != 1 {
			t.Fatal("Overflowing answer was not continued in a portion", focused.Load(), analysis["notes"], analysis["uncovered_elements"], analysis["memory_status"])
		}
	})
}

func knowledgeTestProse(words int) string {
	var text strings.Builder
	for i := 0; i < words; i++ {
		fmt.Fprintf(&text, "свойство%d ", i*7919%100003)
	}
	return text.String()
}

// A card citing a whole section (more than 4000 characters) used to reject the
// analysis of the entire file after the repair attempts.
func TestFolderKnowledgeDropsUnrepairedCardAndContinuesInPortion(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	long := "description: " + knowledgeTestProse(600)
	check(os.WriteFile(filepath.Join(root, "demo-sys.yaml"), []byte("id: DEMO.a\nid: DEMO.b\n"+long+"\nid: DEMO.c\n"), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_unrepaired", "label": "Synthetic unrepaired", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var first, focused atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Synthetic"}
		}
		card := func(id string, evidence []M) M {
			return M{"object_id": id, "aspects": []string{}, "key": id, "title": "Объект " + id, "content": "Описание " + id, "evidence": evidence}
		}
		if focus := obj(input, "focus"); len(focus) > 0 {
			focused.Add(1)
			notes := []M{}
			for _, id := range stringsArray(focus["element_ids"]) {
				notes = append(notes, card(id, knowledgeTestEvidence(input, "id: "+id)))
			}
			return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Порция", "notes": notes, "limitations": []string{}}
		}
		first.Add(1)
		objects := []M{}
		for i, id := range []string{"DEMO.a", "DEMO.b", "DEMO.c"} {
			objects = append(objects, M{"id": id, "name": id, "level": "контейнер", "start_line": []int{1, 2, 4}[i], "end_line": []int{1, 3, 4}[i]})
		}
		// The model keeps citing the whole section of DEMO.b despite feedback.
		section := knowledgeTestEvidence(input, "id: DEMO.b\n"+long)
		notes := []M{card("DEMO.a", knowledgeTestEvidence(input, "id: DEMO.a")), card("DEMO.b", section), card("DEMO.c", knowledgeTestEvidence(input, "id: DEMO.c"))}
		return M{"objects": objects, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Три объекта", "notes": notes, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_unrepaired'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]), "metadata"), "knowledge_analysis")
		rejected := workflowRecords(analysis["rejected_cards"])
		if analysis["memory_status"] != "saved" || num(analysis, "notes") != 3 || analysis["uncovered_elements"] != nil || first.Load() != 3 || focused.Load() != 1 || len(rejected) != 1 || rejected[0]["key"] != "DEMO.b" {
			t.Fatal("Unrepaired card rejected the whole document", first.Load(), focused.Load(), analysis["notes"], analysis["uncovered_elements"], analysis["memory_status"], rejected)
		}
		if !strings.Contains(strings.Join(stringsArray(analysis["limitations"]), "\n"), "Отклонены карточки") {
			t.Fatal("Dropped card is not reported", analysis["limitations"])
		}
	})
}

// A container file failed because the model asked for a resource ID that is
// not in the inventory; the model now sees the unknown IDs and continues.
func TestFolderKnowledgeUnknownResourceIsReportedToModel(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	const content = "systems: SYNTHETIC_B"
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte(content), 0600))
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-architecture"), "references/rules.md": []byte("Preserve source IDs.")}), "", 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_unknown_resource", "label": "Synthetic architecture", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var turns atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{"synthetic-architecture"}, "reason": "Architecture document"}
		}
		if turns.Add(1) == 1 {
			return M{"objects": []M{}, "references": []M{}, "action": "read", "resource_ids": []string{"references/rules.md"}, "summary": "", "notes": []M{}, "limitations": []string{}}
		}
		if !slices.Contains(stringsArray(obj(input, "resource_read_status")["unknown_ids"]), "references/rules.md") {
			t.Error("Model was not told that the requested resource ID is unknown")
		}
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Architecture analyzed", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "system", "title": "Synthetic system", "content": content, "evidence": knowledgeTestEvidence(input, content)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_unknown_resource'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]), "metadata"), "knowledge_analysis")
		if analysis["memory_status"] != "saved" || turns.Load() != 2 {
			t.Fatal("Unknown resource ID rejected the document", analysis, turns.Load())
		}
	})
}

// A container file was rejected because the model miscopied the 64-character
// document version in every reference; the server owns the version.
func TestFolderKnowledgeIgnoresMiscopiedSourceVersion(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	const content = "systems: SYNTHETIC_C"
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte(content), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_version_copy", "label": "Synthetic", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Synthetic"}
		}
		evidence := knowledgeTestEvidence(input, content)
		evidence[0]["version"] = "0000" + str(evidence[0], "version")[4:]
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Analyzed", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "system", "title": "Synthetic system", "content": content, "evidence": evidence}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_version_copy'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]), "metadata"), "knowledge_analysis")
		evidence := workflowRecords(workflowRecords(analysis["evidence"])[0]["evidence"])
		if analysis["memory_status"] != "saved" || evidence[0]["version"] != doc["version"] {
			t.Fatal("Miscopied source version rejected the document or was stored", analysis["memory_status"], evidence)
		}
	})
}

// Every file of a scan used to spend one model call asking for the same skill
// references; resources the skill declares for indexing are read up front.
func TestFolderKnowledgePreloadsDeclaredSkillResources(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	const content = "systems: SYNTHETIC_D"
	check(os.WriteFile(filepath.Join(root, "model.yaml"), []byte(content), 0600))
	markdown := "---\nname: synthetic-indexing\ndescription: Synthetic architecture indexing\nmetadata:\n  secretary:\n    knowledge_resources:\n      - references/rules.md\n      - references/missing.md\n---\n# Synthetic indexing\nFollow references/rules.md.\n"
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte(markdown), "references/rules.md": []byte("Preserve source IDs."), "references/other.md": []byte("Other notes.")}), "", 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_preload", "label": "Synthetic", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var turns atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{"synthetic-indexing"}, "reason": "Architecture document"}
		}
		turns.Add(1)
		loaded := workflowRecords(input["resources"])
		if len(loaded) != 1 || loaded[0]["path"] != "references/rules.md" || loaded[0]["text"] != "Preserve source IDs." {
			t.Error("Declared resource was not read before the first answer", loaded)
		}
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Analyzed", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "system", "title": "Synthetic system", "content": content, "evidence": knowledgeTestEvidence(input, content)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id='knowledge_preload'")
		q.workflowRAGAnalyze(M{"original": doc, "context": M{}})
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE id=$1", doc["id"]), "metadata"), "knowledge_analysis")
		if analysis["memory_status"] != "saved" || turns.Load() != 1 {
			t.Fatal("Preloaded resources still cost a read turn", analysis["memory_status"], turns.Load())
		}
	})
}

// The skill material is the same for every file of a scan; it must precede the
// file so the model server reuses it as a cached prompt prefix.
func TestFolderKnowledgeInputKeepsSkillMaterialAsSharedPrefix(t *testing.T) {
	skill := []M{{"id": "synthetic-indexing", "instructions": strings.Repeat("Правило. ", 50)}}
	resources := []M{{"id": "r1", "path": "references/rules.md", "text": strings.Repeat("Справочник. ", 50)}}
	analysis := func(content string, focus M) string {
		input := M{"title": content, "content": content, "source_version": content, "coverage": "current_file_only", "selected_skills": skill,
			"inventory": []M{{"id": "r1", "path": "references/rules.md"}}, "resources": resources, "aspects": []M{{"id": "tech_stack"}},
			"document_source": M{"numbered_text": "1\t" + content}, "remaining_read_turns": 11}
		if focus != nil {
			input["focus"], input["remaining_read_turns"] = focus, 10
		}
		text, err := llmUserContent(input)
		check(err)
		return text
	}
	shared := func(a, b string) string {
		n := 0
		for n < min(len(a), len(b)) && a[n] == b[n] {
			n++
		}
		return a[:n]
	}
	first, second := analysis("id: DEMO.first", nil), analysis("id: DEMO.second", nil)
	if prefix := shared(first, second); !strings.Contains(prefix, "Справочник.") || !strings.Contains(prefix, "Правило.") || strings.Contains(prefix, "DEMO.first") {
		t.Fatal("skill material is not a prefix shared by different files", prefix)
	}
	if prefix := shared(first, analysis("id: DEMO.first", M{"element_ids": []string{"DEMO.a"}})); !strings.Contains(prefix, `"numbered_text"`) {
		t.Fatal("a later pass of the same file does not reuse the document prefix", prefix)
	}
	selection, err := llmUserContent(M{"title": "model.yaml", "content": "id: DEMO.first", "skills": []M{{"id": "synthetic-indexing"}}})
	check(err)
	if strings.Index(selection, `"skills"`) > strings.Index(selection, `"content"`) {
		t.Fatal("skill catalog follows the document in skill selection", selection)
	}
}

// A container file referred to its system as "systemId: sys1" while the system
// is "Sys1"; the unique case-insensitive match is the owner.
func TestFolderKnowledgeResolvesOwnerIDInAnotherCase(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	check(os.MkdirAll(filepath.Join(root, "systems", "containers"), 0700))
	check(os.WriteFile(filepath.Join(root, "product.yaml"), []byte("id: P1\nname: Demo product\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "sys.yaml"), []byte("id: Sys1\nowner: P1\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "containers", "c.yaml"), []byte("id: C1\nowner: sys1\n"), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_case", "label": "Synthetic case", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Synthetic"}
		}
		objects, references := knowledgeTestLinks(input)
		first := strings.Split(str(input, "content"), "\n")[0]
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобран файл", "objects": objects, "references": references,
			"notes": []M{{"object_id": "", "aspects": []string{}, "key": first, "title": "Карточка " + first, "content": first, "evidence": knowledgeTestEvidence(input, first)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	for i := 0; i < 40 && s.processRAG(context.Background()); i++ {
	}
	ragJob(t, s, func(q *request) {
		analysis := obj(obj(q.one("SELECT metadata FROM rag_documents WHERE title='systems/containers/c.yaml'"), "metadata"), "knowledge_analysis")
		chain := workflowRecords(workflowRecords(analysis["objects"])[0]["chain"])
		if len(chain) != 2 || chain[0]["id"] != "Sys1" || chain[0]["referenced_as"] != "sys1" || chain[1]["id"] != "P1" {
			t.Fatal("owner spelled in another case was not resolved", chain)
		}
	})
}
