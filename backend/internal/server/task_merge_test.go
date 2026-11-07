package server

import (
	"strings"
	"testing"
	"time"
)

func TestTaskMergePreservesAllContextAndExplicitPrimary(t *testing.T) {
	s := testServer(t)
	var main, other, third, thread, result M
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "merge-demo", "source_type": "imap", "label": "Синтетический источник"})
		events := []M{}
		for _, key := range []string{"first", "second", "extra"} {
			events = append(events, q.insert("communication_events", M{"source_id": "merge-demo", "source_type": "imap", "external_id": key, "event_type": "email", "direction": "INCOMING", "thread_external_id": key, "subject": "Синтетическое обсуждение", "body": strings.Repeat("Описание источника. ", 100), "occurred_at": time.Now(), "content_hash": key, "analysis_state": "COMPLETED"}))
		}
		thread = contextLinkFixtureThread(q, events[0])
		main = q.createTask(M{"title": "Выбранная основная", "description": "Сохранить это описание", "priority": "HIGH", "source_event_id": events[0]["id"], "manually_created": true})
		other = q.createTask(M{"title": "Дубликат из другого источника", "description": "Другое описание", "priority": "LOW", "source_event_id": events[1]["id"], "manually_created": true})
		third = q.createTask(M{"title": "Следующая основная", "manually_created": true})
		q.exec("INSERT INTO conversation_action_sources(task_id,event_id,evidence) VALUES($1,$2,'Дополнительное основание')", other["id"], events[2]["id"])
		result = q.insert("meeting_results", M{"source_id": "merge-demo", "source_event_id": events[2]["id"], "title": "Синтетические итоги", "starts_at": time.Now(), "ends_at": time.Now().Add(time.Hour), "transcript_status": "READY"})
		scope := []any{true, []string{}}
		for _, task := range []M{main, other} {
			q.putContextLink(M{"kind": "task", "id": task["id"], "target_kind": "thread", "target_id": thread["id"], "reason": task["title"]}, scope, "manual", "confirmed")
		}
		q.putContextLink(M{"kind": "result", "id": result["id"], "target_kind": "task", "target_id": other["id"], "relation": "supports", "reason": "Основание из итогов"}, scope, "ai", "confirmed")
		q.putContextLink(M{"kind": "task", "id": main["id"], "target_kind": "task", "target_id": other["id"], "reason": "До объединения"}, scope, "manual", "confirmed")
		q.insert("reminders", M{"task_id": other["id"], "remind_at": time.Now().Add(time.Hour)})
	})
	route := "/api/v1/tasks/" + str(main, "id") + "/merge"
	call(t, s, "POST", route, M{"duplicate_id": other["id"]}, 200)
	call(t, s, "POST", route, M{"duplicate_id": other["id"]}, 200) // retry is idempotent
	call(t, s, "PATCH", "/api/v1/tasks/"+str(other, "id"), M{"status": "NEW"}, 409)
	ragJob(t, s, func(q *request) {
		saved := q.taskRead(q.get("tasks", main["id"]))
		if saved["title"] != main["title"] || saved["description"] != main["description"] || saved["priority"] != "HIGH" {
			t.Fatal("primary fields changed", saved)
		}
		if q.taskRead(q.get("tasks", other["id"]))["merged_into_id"] != main["id"] {
			t.Fatal("duplicate not archived")
		}
		if len(q.rows("SELECT 1 FROM task_merges")) != 1 {
			t.Fatal("retry duplicated audit")
		}
		sources := q.taskSourceCards(str(main, "id"))
		if len(sources) != 3 {
			t.Fatal("lost source cards", sources)
		}
		for _, source := range sources {
			if len([]rune(str(source, "summary"))) > 420 {
				t.Fatal("source card is unbounded")
			}
		}
		shared := q.one("SELECT * FROM context_links WHERE left_kind='task' AND left_id=$1 AND right_kind='thread' AND right_id=$2", main["id"], thread["id"])
		if !strings.Contains(str(shared, "reason"), str(main, "title")) || !strings.Contains(str(shared, "reason"), str(other, "title")) {
			t.Fatal("lost duplicate link reason")
		}
		if len(q.rows("SELECT 1 FROM context_links WHERE (left_kind='task' AND left_id=$1) OR (right_kind='task' AND right_id=$1)", other["id"])) != 0 {
			t.Fatal("links still point to duplicate")
		}
		if len(q.rows("SELECT 1 FROM context_links WHERE left_id=right_id AND left_kind=right_kind")) != 0 {
			t.Fatal("self-link")
		}
		reverse := q.relatedContext("result", str(result, "id"), []any{true, []string{}})
		if len(reverse) != 1 || reverse[0]["id"] != main["id"] || reverse[0]["relation"] != "supports" || reverse[0]["left_kind"] != "result" {
			t.Fatal("reverse direction lost", reverse)
		}
		if len(q.rows("SELECT 1 FROM reminders WHERE task_id=$1 AND enabled", main["id"])) != 1 {
			t.Fatal("reminder not moved")
		}
		q.updateTask(other["id"], M{"status": "NEW", "title": "Повторный импорт"})
		if q.get("tasks", other["id"])["status"] != "CANCELLED" {
			t.Fatal("import reopened absorbed task")
		}
	})
	// Either chosen record may be primary; merging a previous primary retains its members.
	call(t, s, "POST", "/api/v1/tasks/"+str(third, "id")+"/merge", M{"duplicate_id": main["id"]}, 200)
	call(t, s, "POST", route, M{"duplicate_id": third["id"]}, 409)
	ragJob(t, s, func(q *request) {
		if len(q.taskSourceCards(str(third, "id"))) != 3 || q.get("tasks", other["id"])["merged_into_id"] != third["id"] {
			t.Fatal("chained merge lost sources")
		}
		found := workflowRecords(q.searchContextEntities(M{"kind": "task"}, []any{true, []string{}})["items"])
		if len(found) != 1 || found[0]["id"] != third["id"] {
			t.Fatal("absorbed task is still offered for linking", found)
		}
	})
}
