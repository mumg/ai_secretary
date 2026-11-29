package server

import (
	"encoding/json"
	"strings"
)

// Keep old task references usable without rewriting conversation history.
func (q *request) primaryTask(id string) M {
	seen := map[string]bool{}
	for {
		if seen[id] {
			fail(409, "Обнаружен цикл объединения задач")
		}
		seen[id] = true
		task := q.get("tasks", id)
		next := str(task, "merged_into_id")
		if next == "" {
			return task
		}
		id = next
	}
}

// All task writes use this lock, including importers. The chosen primary is
// explicit: neither similarity nor request order chooses it on the user's behalf.
func (q *request) mergeTasks(primaryID, duplicateID string) M {
	primaryID, duplicateID = strings.ToLower(primaryID), strings.ToLower(duplicateID)
	if !validUUID(primaryID) || !validUUID(duplicateID) || primaryID == duplicateID {
		fail(422, "Выберите две разные задачи и основную из них")
	}
	q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
	q.rows("SELECT id FROM tasks WHERE id IN ($1,$2) ORDER BY id FOR UPDATE", primaryID, duplicateID)
	primary, duplicate := q.get("tasks", primaryID), q.get("tasks", duplicateID)
	if str(primary, "merged_into_id") != "" {
		fail(409, "Основная задача уже объединена. Откройте её основную задачу")
	}
	if str(duplicate, "merged_into_id") == primaryID {
		return M{"task": q.taskRead(primary), "already_merged": true}
	}
	if str(duplicate, "merged_into_id") != "" {
		fail(409, "Дубликат уже объединён с другой задачей. Обновите список")
	}
	links := q.rows(`SELECT * FROM context_links WHERE (left_kind='task' AND left_id IN ($1,$2)) OR (right_kind='task' AND right_id IN ($1,$2)) ORDER BY id FOR UPDATE`, primaryID, duplicateID)
	q.exec(`INSERT INTO task_merges(primary_id,duplicate_id,primary_snapshot,duplicate_snapshot,links_snapshot) VALUES($1,$2,$3,$4,$5)`, primaryID, duplicateID, must(json.Marshal(primary)), must(json.Marshal(duplicate)), must(json.Marshal(links)))
	for _, link := range links {
		ak, ai, bk, bi := str(link, "left_kind"), str(link, "left_id"), str(link, "right_kind"), str(link, "right_id")
		if !(ak == "task" && ai == duplicateID || bk == "task" && bi == duplicateID) {
			continue
		}
		if ak == "task" && ai == duplicateID {
			ai = primaryID
		}
		if bk == "task" && bi == duplicateID {
			bi = primaryID
		}
		q.exec("DELETE FROM context_links WHERE id=$1", link["id"])
		if ak == bk && ai == bi {
			continue
		}
		ak, ai, bk, bi = canonicalContextLink(ak, ai, bk, bi, str(link, "relation"))
		q.exec(`INSERT INTO context_links(id,left_kind,left_id,right_kind,right_id,relation,state,origin,reason,created_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT(left_kind,left_id,right_kind,right_id,relation) DO UPDATE SET
 state=CASE WHEN context_links.state='confirmed' OR excluded.state='confirmed' THEN 'confirmed' WHEN context_links.state='suggested' OR excluded.state='suggested' THEN 'suggested' ELSE 'rejected' END,
 reason=CASE WHEN context_links.reason=excluded.reason THEN context_links.reason ELSE context_links.reason||E'\n'||excluded.reason END,
 updated_at=now()`, link["id"], ak, ai, bk, bi, link["relation"], link["state"], link["origin"], link["reason"], link["created_at"])
	}
	// Retain each original evidence record, while making it available from the primary.
	q.exec(`INSERT INTO conversation_action_sources(task_id,event_id,evidence)
 SELECT $1,source_event_id,string_agg(DISTINCT coalesce(evidence,''),E'\n') FROM tasks
 WHERE (id IN ($1,$2) OR merged_into_id IN ($1,$2)) AND source_event_id IS NOT NULL GROUP BY source_event_id
 ON CONFLICT(task_id,event_id) DO UPDATE SET evidence=CASE WHEN conversation_action_sources.evidence=excluded.evidence THEN conversation_action_sources.evidence ELSE conversation_action_sources.evidence||E'\n'||excluded.evidence END`, primaryID, duplicateID)
	q.exec(`INSERT INTO conversation_action_sources(task_id,event_id,evidence)
 SELECT $1,event_id,evidence FROM conversation_action_sources WHERE task_id=$2
 ON CONFLICT(task_id,event_id) DO UPDATE SET evidence=CASE WHEN conversation_action_sources.evidence=excluded.evidence THEN conversation_action_sources.evidence ELSE conversation_action_sources.evidence||E'\n'||excluded.evidence END`, primaryID, duplicateID)
	q.exec(`UPDATE reminders SET task_id=$1,enabled=enabled AND $3,updated_at=now() WHERE task_id=$2`, primaryID, duplicateID, primary["status"] != "COMPLETED" && primary["status"] != "CANCELLED")
	q.exec(`UPDATE tasks SET merged_into_id=$1 WHERE merged_into_id=$2`, primaryID, duplicateID)
	q.update("tasks", duplicateID, M{"merged_into_id": primaryID, "merged_at": q.now(), "status": "CANCELLED", "viewed_at": q.now()})
	importance := M{}
	if boolean(duplicate, "ai_important") && !boolean(primary, "ai_important") {
		importance["ai_important"] = true
	}
	if primary["manual_important"] == nil && duplicate["manual_important"] != nil {
		importance["manual_important"] = duplicate["manual_important"]
	}
	if len(importance) > 0 {
		q.update("tasks", primaryID, importance)
	}
	// Make primary and inherited source conversations explicit context links too.
	for _, source := range q.taskSourceCards(primaryID) {
		kind, id := "event", str(source, "id")
		if str(source, "thread_id") != "" {
			kind, id = "thread", str(source, "thread_id")
		}
		if len(q.rows(`SELECT 1 FROM context_entities WHERE kind=$1 AND id=$2`, kind, id)) == 0 {
			continue
		}
		ak, ai, bk, bi := canonicalContextLink("task", primaryID, kind, id, "related")
		q.exec(`INSERT INTO context_links(left_kind,left_id,right_kind,right_id,relation,state,origin,reason)
 VALUES($1,$2,$3,$4,'related','confirmed','manual','Первоисточник объединённой задачи')
 ON CONFLICT(left_kind,left_id,right_kind,right_id,relation) DO UPDATE SET state='confirmed',updated_at=now()`, ak, ai, bk, bi)
	}
	q.rebuildPlan()
	return M{"task": q.taskRead(q.get("tasks", primaryID)), "already_merged": false}
}

func (q *request) mutableTask(id string) M {
	q.exec("SELECT pg_advisory_xact_lock($1)", taskWriteLock)
	task := q.get("tasks", id)
	if str(task, "merged_into_id") != "" {
		fail(409, "Задача объединена. Изменяйте основную задачу")
	}
	return task
}

func (q *request) taskSourceCards(id string) []M {
	return q.rows(`WITH members AS (SELECT id,source_event_id FROM tasks WHERE id=$1 OR merged_into_id=$1),
 sources AS (SELECT source_event_id AS event_id FROM members UNION SELECT s.event_id FROM conversation_action_sources s JOIN members m ON m.id=s.task_id)
 SELECT e.id,e.subject,e.author,e.occurred_at,e.source_url,s.label AS source_label,t.id AS thread_id,
 left(coalesce(nullif(e.semantic_summary,''),nullif(e.analysis_result->>'summary',''),e.body,''),420) AS summary,
 CASE WHEN nullif(e.semantic_summary,'') IS NOT NULL OR nullif(e.analysis_result->>'summary','') IS NOT NULL THEN 'summary' ELSE 'excerpt' END AS summary_kind
 FROM sources refs JOIN communication_events e ON e.id=refs.event_id
 JOIN communication_sources s ON s.id=e.source_id
 LEFT JOIN conversation_threads t ON t.source_id=e.source_id AND t.thread_external_id=e.thread_external_id
 ORDER BY e.occurred_at,e.id`, id)
}
