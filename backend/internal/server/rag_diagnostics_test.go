package server

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestKnowledgeDiagnosticsPreserveRejectedCardIgnoreAndChatGuidance(t *testing.T) {
	s := testServer(t)
	fakeRAGEmbed(t)
	root := t.TempDir()
	check(os.WriteFile(filepath.Join(root, "guide.md"), []byte("Демонстрационный сервис хранит журнал."), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "diagnostic_demo", "label": "Демонстрационные материалы", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var repaired atomic.Bool
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{}, "reason": "Общий анализ"}
		}
		quote := "Вымышленная цитата, отсутствующая в документе."
		if repaired.Load() {
			if input["user_guidance"] != "Сохранить только факт хранения журнала." {
				t.Error("user guidance missing", input["user_guidance"])
			}
			quote = str(input, "content")
		}
		return M{"objects": []M{}, "references": []M{}, "action": "finish", "resource_ids": []string{}, "summary": "Демонстрация", "notes": []M{{"object_id": "", "aspects": []string{}, "key": "log", "title": "Хранение журнала", "content": "Сервис хранит журнал.", "evidence": knowledgeTestEvidence(input, quote)}}, "limitations": []string{}}
	})
	if !s.processRAGFolder(context.Background()) || !s.processRAG(context.Background()) {
		t.Fatal("pipeline did not run")
	}
	tool := func(kind string, args M) M {
		var result M
		ragJob(t, s, func(q *request) {
			env := M{"original": M{}, "context": M{}}
			q.workflowKnowledgeTool(workflowNode{Type: kind, Parameters: args}, env)
			result = obj(obj(env, "context"), "tool_result")
		})
		return result
	}
	list := tool("core.knowledge.diagnose", M{})
	items := workflowRecords(list["items"])
	if len(items) != 1 {
		t.Fatal("missing rejected card", list)
	}
	diagnostic := items[0]
	cards := workflowRecords(diagnostic["cards"])
	if !boolean(diagnostic, "snapshot_available") || len(cards) != 1 || boolean(workflowRecords(cards[0]["evidence"])[0], "matches_source") {
		t.Fatal("rejected evidence was lost", diagnostic)
	}
	id := str(diagnostic, "id")
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM memory_entries"), "n") != 0 {
			t.Fatal("invalid card entered memory")
		}
	})
	decision := M{"id": id, "version": diagnostic["version"], "diagnostic_key": diagnostic["diagnostic_key"], "ignored": true}
	tool("core.knowledge.ignore", decision)
	list = tool("core.knowledge.diagnose", M{})
	if len(workflowRecords(list["items"])) != 0 {
		t.Fatal("ignored diagnostic remained visible")
	}
	list = tool("core.knowledge.diagnose", M{"include_ignored": true})
	if !boolean(workflowRecords(list["items"])[0], "ignored") {
		t.Fatal("ignored diagnostic cannot be recovered")
	}
	ragJob(t, s, func(q *request) {
		var caught apiError
		func() {
			defer func() { caught, _ = recover().(apiError) }()
			q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.ignore", Parameters: M{"id": id, "version": "obsolete", "diagnostic_key": diagnostic["diagnostic_key"], "ignored": true}}, M{"original": M{}, "context": M{}})
		}()
		if caught.Status != 409 {
			t.Fatal("stale ignore accepted", caught)
		}
	})
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE id=$1", id)
		if doc["state"] != "FAILED" || num(q.ragQueueStatus(), "rag_failed") != 1 {
			t.Fatal("ignore forged successful indexing")
		}
		env := M{"original": M{}, "context": M{}}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.diagnose", Parameters: M{"id": id, "version": doc["version"]}}, env)
		if !boolean(obj(obj(env, "context"), "tool_result"), "snapshot_available") {
			t.Fatal("AI cannot read diagnostic evidence")
		}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.reanalyze", Parameters: M{"id": id, "version": doc["version"], "diagnostic_key": diagnostic["diagnostic_key"], "instructions": "Сохранить только факт хранения журнала."}}, env)
		if !boolean(obj(obj(env, "context"), "tool_result"), "queued") {
			t.Fatal("correction not queued")
		}
	})
	repaired.Store(true)
	if !s.processRAG(context.Background()) {
		t.Fatal("corrected analysis did not resume")
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE id=$1", id)
		if doc["state"] != "READY" || obj(obj(doc, "metadata"), "knowledge_analysis")["memory_status"] != "saved" {
			t.Fatal("corrected document not indexed", doc["state"])
		}
	})
}

func TestKnowledgeDiagnosticMissingSnapshotIsExplicit(t *testing.T) {
	doc := M{"id": newID(), "version": "v1", "state": "FAILED", "error": "Document knowledge quote is not in the source (note 7, evidence 0)", "content": "Демонстрационный текст.", "metadata": M{}}
	diagnostic := documentDiagnostic(doc)
	if boolean(diagnostic, "snapshot_available") || str(diagnostic, "limitation") == "" || len(workflowRecords(diagnostic["cards"])) != 0 || boolean(diagnostic, "retry_scheduled") {
		t.Fatal("invented a missing card or retry", diagnostic)
	}
	doc["metadata"] = M{"knowledge_diagnostic_ignored": M{"key": diagnostic["diagnostic_key"]}}
	if !boolean(documentDiagnostic(doc), "ignored") {
		t.Fatal("ignore not retained")
	}
	doc["version"] = "v2"
	if boolean(documentDiagnostic(doc), "ignored") {
		t.Fatal("ignore hid a new document version")
	}
}
