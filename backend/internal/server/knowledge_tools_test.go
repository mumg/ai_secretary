package server

import "testing"

func TestKnowledgeReadersEnforceSpaceVersionAndUnicodePages(t *testing.T) {
	s := testServer(t)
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
		}{{M{}, doc["version"], 404}, {M{"tag_ids": []any{space["id"]}}, "obsolete", 409}} {
			var caught apiError
			func() {
				defer func() { caught, _ = recover().(apiError) }()
				q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.read", Parameters: M{"id": doc["id"], "version": sample.version}}, M{"original": sample.original, "context": M{}})
			}()
			if caught.Status != sample.status {
				t.Fatal("Knowledge access/version check failed", caught, sample.status)
			}
		}
	})
}
