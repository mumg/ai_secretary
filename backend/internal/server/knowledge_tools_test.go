package server

import (
	"strings"
	"testing"
)

func TestKnowledgeReadersEnforceSpaceVersionAndUnicodePages(t *testing.T) {
	s := testServer(t)
	other := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Другая ветка"}, 201).(map[string]any))
	space := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационное пространство"}, 201).(map[string]any))
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_read_demo", "label": "Демонстрационный источник", "source_type": "folder", "tag_ids": []any{space["id"]}, "settings": M{"root": t.TempDir()}}, 201).(map[string]any))
	ragJob(t, s, func(q *request) {
		doc := q.ragPutDocument("file", "knowledge-read", "knowledge_read_demo", str(obj(created, "folder"), "id"), "model.yaml", "Имя: Демонстрация\n", M{"path": "model.yaml", "truncated": false})
		env := M{"original": M{"tag_ids": []any{space["id"]}}, "context": M{}}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.list", Parameters: M{}}, env)
		items := workflowRecords(obj(obj(env, "context"), "tool_result")["items"])
		if len(items) != 1 || items[0]["id"] != doc["id"] {
			t.Fatal("Source document not listed", items)
		}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.read", Parameters: M{"id": doc["id"], "version": doc["version"], "limit": 100}}, env)
		if str(obj(obj(env, "context"), "tool_result"), "text") != "Имя: Демонстрация\n" {
			t.Fatal("Original text changed")
		}
		for _, sample := range []struct {
			original M
			version  any
			status   int
		}{{M{"tag_ids": []any{other["id"]}}, doc["version"], 404}, {M{"tag_ids": []any{space["id"]}}, "obsolete", 409}} {
			var caught apiError
			func() {
				defer func() { caught, _ = recover().(apiError) }()
				q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.read", Parameters: M{"id": doc["id"], "version": sample.version}}, M{"original": sample.original, "context": M{}})
			}()
			if caught.Status != sample.status {
				t.Fatal("Knowledge access/version check failed", caught, sample.status)
			}
			for _, kind := range []string{"core.knowledge.diagnose", "core.knowledge.ignore", "core.knowledge.reanalyze"} {
				func() {
					defer func() { caught, _ = recover().(apiError) }()
					q.workflowKnowledgeTool(workflowNode{Type: kind, Parameters: M{"id": doc["id"], "version": sample.version}}, M{"original": sample.original, "context": M{}})
				}()
				if caught.Status != sample.status {
					t.Fatal("Diagnostic tool bypassed space/version guard", kind, caught, sample.status)
				}
			}
		}
	})
}

func TestKnowledgeDiagnosticsFindFolderAndExplainScope(t *testing.T) {
	s := testServer(t)
	root := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационный корень"}, 201).(map[string]any))
	parent := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационная ветка", "parent_id": root["id"]}, 201).(map[string]any))
	sibling := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Соседняя ветка", "parent_id": root["id"]}, 201).(map[string]any))
	space := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационная архитектура", "parent_id": parent["id"]}, 201).(map[string]any))
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": "folder_synthetic_scope", "label": "DEMO_4000", "source_type": "folder", "tag_ids": []any{space["id"]}, "settings": M{"root": t.TempDir()}}, 201).(map[string]any))
	ragJob(t, s, func(q *request) {
		folderID := str(obj(created, "folder"), "id")
		for _, name := range []string{"service-a.yaml", "service-b.yaml", "service-c.yaml", "service-d.yaml"} {
			doc := q.ragPutDocument("file", folderID+":"+name, "folder_synthetic_scope", folderID, name, "Синтетическое приватное содержимое", M{"path": "models/" + name})
			q.exec(`UPDATE rag_documents SET state='FAILED',error='Document knowledge quote is not in the source (note 0, evidence 0)' WHERE id=$1`, doc["id"])
		}
		invoke := func(kind string, args, original M) M {
			env := M{"original": original, "context": M{}}
			q.workflowKnowledgeTool(workflowNode{Type: kind, Parameters: args}, env)
			return obj(obj(env, "context"), "tool_result")
		}
		for _, kind := range []string{"core.knowledge.list", "core.knowledge.diagnose"} {
			for _, args := range []M{{"query": "DEMO_4000"}, {"source_id": "DEMO_4000"}, {"folder_id": folderID}} {
				result := invoke(kind, args, M{"tag_ids": []any{sibling["id"]}})
				matches := workflowRecords(result["source_matches"])
				if len(workflowRecords(result["items"])) != 0 || len(matches) != 1 || num(matches[0], "document_errors") != 4 || !boolean(matches[0], "requires_space_switch") || matches[0]["project_id"] != space["id"] {
					t.Fatal("folder errors confused with absence", kind, result)
				}
				if boolean(obj(result, "scope"), "all_projects") || str(result, "scope_notice") == "" {
					t.Fatal("missing scope explanation", result)
				}
				raw := string(workflowJSON(result))
				for _, forbidden := range []string{"Синтетическое приватное содержимое", "service-a.yaml", "Document knowledge quote"} {
					if strings.Contains(raw, forbidden) {
						t.Fatal("out-of-scope document data leaked")
					}
				}
				outside := invoke(kind, args, M{"tag_ids": []any{sibling["id"]}})
				if len(workflowRecords(outside["items"])) != 0 || !boolean(workflowRecords(outside["source_matches"])[0], "requires_space_switch") {
					t.Fatal("sibling branch was included", outside)
				}
				for _, original := range []M{{}, {"tag_ids": []any{}, "all_projects": false}, {"tag_ids": []any{space["id"]}}, {"tag_ids": []any{root["id"]}}, {"tag_ids": []any{parent["id"]}}, {"tag_ids": []any{root["id"], parent["id"]}}, {"all_projects": true}} {
					result = invoke(kind, args, original)
					if len(workflowRecords(result["items"])) != 4 || boolean(workflowRecords(result["source_matches"])[0], "requires_space_switch") || boolean(result, "has_more") {
						t.Fatal("folder name failed inside correct scope", kind, result)
					}
					if len(stringsArray(original["tag_ids"])) == 0 && !boolean(obj(result, "scope"), "all_projects") {
						t.Fatal("root scope misrepresented", result)
					}
					item := workflowRecords(result["items"])[0]
					read := invoke("core.knowledge.read", M{"id": item["id"], "version": item["version"]}, original)
					if !strings.Contains(str(read, "text"), "Синтетическое приватное содержимое") {
						t.Fatal("root/ancestor could not read diagnostic source", read)
					}
				}
			}
			byPath := invoke(kind, M{"query": "models/service-a"}, M{"tag_ids": []any{space["id"]}})
			if len(workflowRecords(byPath["items"])) != 1 {
				t.Fatal("path filtering broken", byPath)
			}
			missing := invoke(kind, M{"query": "absent-synthetic-folder"}, M{})
			if len(workflowRecords(missing["source_matches"])) != 0 {
				t.Fatal("invented folder match")
			}
		}
	})
}
