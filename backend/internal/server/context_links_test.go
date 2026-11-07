package server

import (
	"testing"
	"time"
)

func TestContextLinkReasonIsOptional(t *testing.T) {
	s := testServer(t)
	var first, second M
	ragJob(t, s, func(q *request) {
		first = q.createTask(M{"title": "Синтетическая задача", "manually_created": true})
		second = q.createTask(M{"title": "Связанный синтетический материал", "manually_created": true})
	})
	for _, reason := range []any{nil, "", "   "} {
		body := M{"kind": "task", "id": first["id"], "target_kind": "task", "target_id": second["id"]}
		if reason != nil {
			body["reason"] = reason
		}
		call(t, s, "POST", "/api/v1/context-links", body, 200)
	}
	ragJob(t, s, func(q *request) {
		links := workflowRecords(q.contextLinks("task", str(first, "id"), []any{true, []string{}}, 0, 30)["items"])
		if len(links) != 1 || links[0]["reason"] != "" || links[0]["state"] != "confirmed" {
			t.Fatal("empty reason prevented a normal contextual link", links)
		}
	})
}

func TestContextLinksManualCreationAndRemoval(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "context-demo", "source_type": "imap", "label": "Тестовый источник"})
		task := q.createTask(M{"title": "Проверить синтетический протокол", "description": "Синтетический протокол согласования", "manually_created": true})
		event := q.insert("communication_events", M{"source_id": "context-demo", "source_type": "imap", "external_id": "demo-1", "event_type": "email", "direction": "INCOMING", "thread_external_id": "demo-thread", "subject": "Синтетический протокол согласования", "body": "Подготовлен синтетический протокол согласования.", "occurred_at": time.Now(), "content_hash": "synthetic", "analysis_state": "COMPLETED"})
		thread := contextLinkFixtureThread(q, event)
		scope := []any{true, []string{}}
		links := workflowRecords(q.contextLinks("task", str(task, "id"), scope, 0, 30)["items"])
		if len(links) != 0 {
			t.Fatal("material was linked without user action", links)
		}
		args := M{"kind": "thread", "id": thread["id"], "target_kind": "task", "target_id": task["id"], "reason": "Обсуждается протокол"}
		link := q.putContextLink(args, scope, "manual", "confirmed")
		q.removeContextLink(str(link, "id"), scope)
		if len(workflowRecords(q.contextLinks("task", str(task, "id"), scope, 0, 30)["items"])) != 0 {
			t.Fatal("removed link is visible")
		}
		args["kind"], args["id"], args["target_kind"], args["target_id"] = "task", task["id"], "thread", thread["id"]
		restored := q.putContextLink(args, scope, "manual", "confirmed")
		if restored["id"] != link["id"] || restored["state"] != "confirmed" {
			t.Fatal("reverse manual link was not restored", restored)
		}
		related := q.relatedContext("task", str(task, "id"), scope)
		if len(related) != 1 || related[0]["id"] != thread["id"] || str(related[0], "content") == "" {
			t.Fatal("context not supplied", related)
		}
		q.exec("DELETE FROM tasks WHERE id=$1", task["id"])
		if len(q.rows("SELECT id FROM context_links WHERE id=$1", link["id"])) != 0 {
			t.Fatal("orphaned link")
		}
	})
}

func TestContextLinksScopesDirectionAndOpenTasks(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		root := q.insert("tags", M{"name": "Тестовый корень", "normalized_name": "тестовый корень"})
		child := q.insert("tags", M{"name": "Тестовый потомок", "normalized_name": "тестовый потомок", "parent_id": root["id"]})
		other := q.insert("tags", M{"name": "Иная ветка", "normalized_name": "иная ветка"})
		q.insert("communication_sources", M{"id": "context-scoped", "source_type": "imap", "label": "Тестовый источник"})
		q.exec("INSERT INTO communication_source_tags(source_id,tag_id) VALUES($1,$2)", "context-scoped", child["id"])
		event := q.insert("communication_events", M{"source_id": "context-scoped", "source_type": "imap", "external_id": "demo-2", "event_type": "email", "direction": "INCOMING", "subject": "Обсуждение демонстрационного протокола", "body": "Демонстрационный протокол согласован.", "occurred_at": time.Now(), "content_hash": "synthetic", "analysis_state": "COMPLETED"})
		task := q.createTask(M{"title": "Обсуждение демонстрационного протокола", "status": "COMPLETED", "source_event_id": event["id"], "manually_created": true})
		scope := q.contextScope(M{"tag_ids": []string{str(root, "id")}})
		if len(workflowRecords(q.contextLinks("event", str(event, "id"), scope, 0, 30)["items"])) != 0 {
			t.Fatal("new material linked closed task")
		}
		args := M{"kind": "task", "id": task["id"], "target_kind": "event", "target_id": event["id"], "relation": "depends_on", "reason": "Синтетическая зависимость"}
		link := q.putContextLink(args, scope, "ai", "confirmed")
		if link["left_kind"] != "task" {
			t.Fatal("direction changed")
		}
		hidden := q.relatedContext("task", str(task, "id"), q.contextScope(M{"tag_ids": []string{str(other, "id")}}))
		if len(hidden) != 0 {
			t.Fatal("link expanded space scope")
		}
		rootView := q.relatedContext("event", str(event, "id"), q.contextScope(M{}))
		if len(rootView) != 1 {
			t.Fatal("root or reverse read missing")
		}
		env := M{"original": M{}, "context": M{}}
		q.workflowContextLinks(workflowNode{Type: "core.links.list", Parameters: M{"kind": "event", "id": event["id"]}}, env)
		if len(workflowRecords(obj(obj(env, "context"), "tool_result")["items"])) != 1 {
			t.Fatal("AI tool omitted context")
		}
	})
}

func contextLinkFixtureThread(q *request, event M) M {
	return q.insert("conversation_threads", M{"source_id": event["source_id"], "source_type": "imap", "thread_external_id": event["thread_external_id"], "title": "Обсуждение", "summary": "Сохранённая сводка переписки", "first_event_at": event["occurred_at"], "last_event_at": event["occurred_at"], "latest_event_id": event["id"]})
}

func TestContextSearchUsesWholeConversations(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		task := q.createTask(M{"title": "Синтетический протокол согласования", "manually_created": true})
		scope := []any{true, []string{}}
		threads := []M{}
		for _, source := range []string{"chain-demo-a", "chain-demo-b"} {
			q.insert("communication_sources", M{"id": source, "source_type": "imap", "label": "Тестовый источник"})
			var first M
			for i := 0; i < 2; i++ {
				event := q.insert("communication_events", M{"source_id": source, "source_type": "imap", "external_id": newID(), "event_type": "email", "direction": "INCOMING", "thread_external_id": "shared-external-key", "subject": "Обсуждение", "body": "Синтетический протокол согласования", "occurred_at": time.Now(), "content_hash": "synthetic", "analysis_state": "COMPLETED"})
				if i == 0 {
					first = event
					threads = append(threads, contextLinkFixtureThread(q, event))
				}
			}
			// Search must still use the remaining older message in the conversation.
			q.update("communication_events", first["id"], M{"body": "Другой вопрос"})
		}
		links := workflowRecords(q.contextLinks("task", str(task, "id"), scope, 0, 30)["items"])
		if len(links) != 0 {
			t.Fatal("automatic context matching is disabled", links)
		}
		if len(q.rows("SELECT 1 FROM pg_tables WHERE schemaname=current_schema() AND tablename IN ('context_match_queue','context_task_embeddings')")) != 0 {
			t.Fatal("automatic matching infrastructure retained")
		}
		found := workflowRecords(q.searchContextEntities(M{"kind": "thread", "query": "Синтетический протокол"}, scope)["items"])
		if len(found) != 2 {
			t.Fatal("conversation search ignored message content", found)
		}
		for _, item := range workflowRecords(q.searchContextEntities(M{}, scope)["items"]) {
			if item["kind"] == "event" {
				t.Fatal("default picker suggests individual messages")
			}
		}
	})
}
