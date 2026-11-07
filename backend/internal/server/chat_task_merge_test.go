package server

import (
	"testing"
	"time"
)

func TestChatResolvesMergedTaskContext(t *testing.T) {
	s := testServer(t)
	var duplicate, primary, next, target M
	ragJob(t, s, func(q *request) {
		duplicate = q.createTask(M{"title": "Синтетический дубликат", "manually_created": true})
		primary = q.createTask(M{"title": "Основная синтетическая задача", "manually_created": true})
		next = q.createTask(M{"title": "Следующая основная задача", "manually_created": true})
		target = q.createTask(M{"title": "Связанный синтетический материал", "manually_created": true})
		q.putContextLink(M{"kind": "task", "id": duplicate["id"], "target_kind": "task", "target_id": target["id"]}, []any{true, []string{}}, "manual", "confirmed")
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": duplicate["id"]}, 201).(map[string]any))
	// A completed pre-merge message must remain byte-for-byte historical context.
	var oldRequest M
	ragJob(t, s, func(q *request) {
		oldRequest = q.insert("chat_requests", M{"session_id": session["id"], "query": "Синтетический старый вопрос", "answer": "Синтетический старый ответ", "status": "COMPLETED", "object_context": q.chatObject("task", str(duplicate, "id"))})
	})
	for _, chosen := range []M{primary, next} {
		absorbed := duplicate
		if chosen["id"] == next["id"] {
			absorbed = primary
		}
		call(t, s, "POST", "/api/v1/tasks/"+str(chosen, "id")+"/merge", M{"duplicate_id": absorbed["id"]}, 200)
		current := M(call(t, s, "GET", "/api/v1/chat/sessions/"+str(session, "id"), nil, 200).(map[string]any))
		if current["title"] != chosen["title"] || current["id"] != session["id"] {
			t.Fatal("existing conversation did not follow primary title", current)
		}
		turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Покажи основную задачу и её связи"}, 202).(map[string]any))
		ragJob(t, s, func(q *request) {
			assertObject := func(object M) {
				data := obj(object, "data")
				if object["id"] != chosen["id"] || data["id"] != chosen["id"] || data["title"] != chosen["title"] || obj(object, "merged_from")["id"] != duplicate["id"] {
					t.Fatal("chat still sees the absorbed task", object)
				}
				links := workflowRecords(data["related_context"])
				if len(links) != 1 || links[0]["id"] != target["id"] {
					t.Fatal("primary links missing from chat", links)
				}
			}
			stored := q.get("chat_requests", turn["id"])
			assertObject(obj(stored, "object_context"))
			assertObject(q.chatScopedObjectPage("task", str(duplicate, "id"), M{}, 0, 30))
			refresh := M{"original": oldRequest, "context": M{}}
			q.workflowExecutionTool(workflowNode{Type: "core.context.refresh", Parameters: M{}}, refresh, M{}, M{})
			assertObject(obj(obj(refresh, "context"), "tool_result"))
			env := M{"original": M{}, "context": M{}}
			q.workflowContextLinks(workflowNode{Type: "core.links.list", Parameters: M{"kind": "task", "id": duplicate["id"]}}, env)
			links := obj(obj(env, "context"), "tool_result")
			if links["id"] != chosen["id"] || links["requested_id"] != duplicate["id"] || len(workflowRecords(links["items"])) != 1 {
				t.Fatal("old task reference did not resolve for AI link tool", links)
			}
			old := q.get("chat_requests", oldRequest["id"])
			if old["answer"] != oldRequest["answer"] || obj(old, "object_context")["id"] != duplicate["id"] {
				t.Fatal("historical message was rewritten")
			}
			// Finish this synthetic request so the next POST creates a new turn.
			q.update("chat_requests", turn["id"], M{"status": "COMPLETED"})
		})
	}
}

func TestMergedChatRelatedContextKeepsSpaceScope(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		allowed := q.insert("tags", M{"name": "Область чата", "normalized_name": "область чата"})
		other := q.insert("tags", M{"name": "Иная область", "normalized_name": "иная область"})
		q.insert("communication_sources", M{"id": "merge-chat-scope", "source_type": "imap", "label": "Синтетический источник"})
		q.exec("INSERT INTO communication_source_tags(source_id,tag_id) VALUES($1,$2)", "merge-chat-scope", other["id"])
		event := q.insert("communication_events", M{"source_id": "merge-chat-scope", "source_type": "imap", "external_id": "hidden", "event_type": "email", "direction": "INCOMING", "subject": "Синтетическое сообщение", "body": "Синтетический текст", "occurred_at": time.Now(), "content_hash": "hidden", "analysis_state": "COMPLETED"})
		duplicate := q.createTask(M{"title": "Дубликат", "manually_created": true})
		primary := q.createTask(M{"title": "Основная", "manually_created": true})
		q.putContextLink(M{"kind": "task", "id": duplicate["id"], "target_kind": "event", "target_id": event["id"]}, []any{true, []string{}}, "manual", "confirmed")
		q.mergeTasks(str(primary, "id"), str(duplicate, "id"))
		object := q.chatScopedObjectPage("task", str(duplicate, "id"), M{"tag_ids": []string{str(allowed, "id")}}, 0, 30)
		if len(workflowRecords(obj(object, "data")["related_context"])) != 0 {
			t.Fatal("merge expanded chat space scope")
		}
	})
}
