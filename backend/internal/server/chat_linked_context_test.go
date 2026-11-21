package server

import (
	"strings"
	"testing"
	"time"
)

func TestChatLinkedReadersPassResponseValidation(t *testing.T) {
	for _, schema := range []string{"ChatStepPlan", "ChatStepFinal"} {
		for _, tool := range []string{"core.links.list", "core.links.read"} {
			decision := M{"action": "prepare_context", "calls": []M{{"tool_id": tool, "arguments": M{"kind": "result", "id": "00000000-0000-4000-8000-000000000001"}}}}
			if _, err := parseLLMContent(string(workflowJSON(decision)), schema); err != nil {
				t.Errorf("response parser rejected %s in %s: %v", tool, schema, err)
			}
		}
	}
}

func chatLinkedMeetingFixture(t *testing.T, s *Server) (M, M) {
	t.Helper()
	var task, result M
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "linked-meeting-demo", "source_type": "imap", "label": "Учебные встречи"})
		event := q.insert("communication_events", M{"source_id": "linked-meeting-demo", "source_type": "imap", "external_id": "protocol", "event_type": "email", "direction": "INCOMING", "subject": "Учебная встреча о пилоте", "body": "Исходная запись обсуждения", "occurred_at": time.Now(), "content_hash": "synthetic", "analysis_state": "COMPLETED"})
		result = q.insert("meeting_results", M{"source_id": event["source_id"], "source_event_id": event["id"], "title": "Итоги учебной встречи", "starts_at": time.Now(), "ends_at": time.Now(), "transcript_status": "READY", "summary": strings.Repeat("Обсудили подготовку учебного пилота. ", 80), "decisions": []string{"Решено: пилот запускаем на трёх учебных складах."}, "agreements": []string{"Проверить готовность стенда."}})
		task = q.createTask(M{"title": "Подготовить учебный пилот", "description": "Учесть приложенные итоги встречи.", "manually_created": true})
	})
	call(t, s, "POST", "/api/v1/context-links", M{"kind": "task", "id": task["id"], "target_kind": "result", "target_id": result["id"]}, 200)
	return task, result
}

// Exercise the same manual link and chat-request APIs as the task card.
func TestChatLinkedMeetingResultsCanBeReadCompletely(t *testing.T) {
	s := testServer(t)
	task, result := chatLinkedMeetingFixture(t, s)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "На скольких складах решили запустить пилот по связанным итогам встречи?"}, 202).(map[string]any))
	ragJob(t, s, func(q *request) {
		original := q.get("chat_requests", turn["id"])
		cards := workflowRecords(obj(obj(original, "object_context"), "data")["related_context"])
		if len(cards) != 1 || cards[0]["id"] != result["id"] {
			t.Fatal("manual meeting link missing from submitted task chat")
		}
		if !boolean(cards[0], "truncated") || obj(cards[0], "read")["tool_id"] != "core.links.read" {
			t.Fatal("meeting decision is silently cut off and the chat has no full-text reader")
		}
		read := obj(cards[0], "read")
		obj(read, "arguments")["limit"] = 1000
		var text strings.Builder
		for {
			value, problem := q.chatPrepareContextCall(read, original)
			if problem != "" {
				t.Fatal(problem)
			}
			text.WriteString(str(value, "content"))
			if value["next_offset"] == nil {
				break
			}
			obj(read, "arguments")["offset"] = value["next_offset"]
			delete(obj(read, "arguments"), "query")
		}
		if !strings.Contains(text.String(), "пилот запускаем на трёх учебных складах") || !strings.Contains(text.String(), "Проверить готовность стенда") {
			t.Fatal("linked meeting decision remains unreadable")
		}
	})
}

func TestChatLinkedContextRefreshesBothDirections(t *testing.T) {
	s := testServer(t)
	task, result := chatLinkedMeetingFixture(t, s)
	ragJob(t, s, func(q *request) {
		original := M{"object_context": q.chatScopedObjectPage("result", str(result, "id"), M{}, 0, 30)}
		links := workflowRecords(obj(obj(original, "object_context"), "data")["related_context"])
		if len(links) != 1 || links[0]["id"] != task["id"] {
			t.Fatal("reverse links missing from meeting chat")
		}
		q.update("meeting_results", result["id"], M{"decisions": []string{"Изменено: пилот на пяти учебных складах."}})
		read, problem := q.chatPrepareContextCall(contextEntityReadCall("result", str(result, "id")), original)
		if problem != "" || !strings.Contains(str(read, "content"), "на пяти учебных складах") {
			t.Fatal("reader returned a stale meeting decision", problem)
		}
		q.removeContextLink(str(links[0], "link_id"), []any{true, []string{}})
		refreshed, problem := q.chatPrepareContextCall(M{"tool_id": "core.context.refresh", "arguments": M{}}, original)
		if problem != "" || len(workflowRecords(obj(refreshed, "data")["related_context"])) != 0 {
			t.Fatal("refresh kept a removed link", problem)
		}
		original["object_context"] = refreshed
		q.putContextLink(M{"kind": "result", "id": result["id"], "target_kind": "task", "target_id": task["id"], "relation": "supports"}, []any{true, []string{}}, "manual", "confirmed")
		refreshed, problem = q.chatPrepareContextCall(M{"tool_id": "core.context.refresh", "arguments": M{}}, original)
		links = workflowRecords(obj(refreshed, "data")["related_context"])
		if problem != "" || len(links) != 1 || links[0]["relation"] != "supports" {
			t.Fatal("link added after opening the chat was not loaded", problem)
		}
	})
}

func TestChatLinkedContextReportsHiddenCards(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		task := q.createTask(M{"title": "Учебная задача", "manually_created": true})
		for range 9 {
			target := q.createTask(M{"title": "Связанный учебный материал", "manually_created": true})
			q.putContextLink(M{"kind": "task", "id": task["id"], "target_kind": "task", "target_id": target["id"]}, []any{true, []string{}}, "manual", "confirmed")
		}
		object := q.chatScopedObjectPage("task", str(task, "id"), M{}, 0, 30)
		data := obj(object, "data")
		if len(workflowRecords(data["related_context"])) != 8 || !boolean(data, "related_context_has_more") {
			t.Fatal("preview silently hides links beyond its limit")
		}
		page, problem := q.chatPrepareContextCall(obj(data, "related_context_read"), M{"object_context": object})
		if problem != "" || len(workflowRecords(page["items"])) != 9 || page["next_offset"] != nil {
			t.Fatal("could not enumerate all linked materials", problem)
		}
	})
}

func TestChatLinkedMaterialReaderKeepsSpaceScope(t *testing.T) {
	s := testServer(t)
	_, result := chatLinkedMeetingFixture(t, s)
	ragJob(t, s, func(q *request) {
		allowed := q.insert("tags", M{"name": "Учебная область", "normalized_name": "учебная область"})
		other := q.insert("tags", M{"name": "Иная область", "normalized_name": "иная область"})
		q.exec("INSERT INTO communication_source_tags(source_id,tag_id) VALUES($1,$2)", "linked-meeting-demo", other["id"])
		read := contextEntityReadCall("result", str(result, "id"))
		value, problem := q.chatPrepareContextCall(read, M{"tag_ids": []string{str(allowed, "id")}})
		if problem == "" || value != nil {
			t.Fatal("explicit link expanded chat scope")
		}
		value, problem = q.chatPrepareContextCall(read, M{"tag_ids": []string{str(other, "id")}})
		if problem != "" || !strings.Contains(str(value, "content"), "пилот запускаем") {
			t.Fatal("reader excluded a material in the selected space", problem)
		}
	})
}
