package server

import (
	"strings"
	"time"
)

var processingQueueNames = []string{"events", "task_extraction", "thread_topics", "contexts"}

func processingToolComponents() []M {
	queue := M{"type": "string", "enum": append([]string{"all"}, processingQueueNames...)}
	oneQueue := M{"type": "string", "enum": processingQueueNames}
	uuid := M{"type": "string", "format": "uuid"}
	defs := []struct {
		id, name, instructions string
		schema                 M
		effect                 bool
	}{
		{"status", "Статус и задания очереди обработки", "Показывает актуальные очереди анализа писем и расшифровок (events), проверки задач (task_extraction), резюме переписок (thread_topics) и контекста встреч (contexts), паузу и ожидание LLM. queue по умолчанию all; query ищет по названию; include_finished=true включает завершённые, отменённые и не запрошенные задания; используй его для проверки статуса конкретной обработки по названию, включая уже готовый результат. По умолчанию список содержит только ожидающие, активные и ошибочные задания; счётчики охватывают все состояния. items содержит проверенные id, queue, status, next_at и ошибки; limit ограничивает только список, counts — полный охват фильтра. truncated=true означает, что список неполный. Очереди чата, доставки писем и индексации не входят в управление этим инструментом; LLM показана только сводно. Для конкретного задания используй id и queue из результата, не угадывай их.", toolObject(M{"queue": queue, "query": M{"type": "string", "maxLength": 200}, "include_finished": M{"type": "boolean"}, "limit": M{"type": "integer", "minimum": 1, "maximum": 100}}), false},
		{"prioritize", "Продвинуть выбранное задание обработки", "Снимает задержку повтора и повышает приоритет одного ожидающего или ошибочного задания в его очереди. queue и id получи через core.processing.status. Не запускает повторно готовый результат, не прерывает активную работу, не обходит порядок писем внутри цепочки и зависимости. При паузе приоритет сохраняется, но фон не возобновляется. status=prioritized означает постановку с приоритетом, а не завершение обработки; running/busy/unchanged — очередь не изменена. Для резюме с отменённой обработкой допускается явный повтор. После действия проверь статус.", toolObject(M{"queue": oneQueue, "id": uuid}, "queue", "id"), true},
		{"clear_preview", "Предпросмотр очистки очереди обработки", "Подготавливает снимок ожидающих заданий для очистки выбранной очереди; all — четыре фоновые очереди из core.processing.status. Исходные сообщения, результаты, задачи и активные задания сохраняются. Возвращает snapshot_id, counts и truncated. Один снимок содержит не более 1000 заданий и действует 15 минут. Предпросмотр ничего не отменяет. Очистка выполняется отдельным core.processing.clear по этому снимку и только по поручению пользователя. Если пользователь не определил очередь, сначала покажи её состав или уточни охват.", toolObject(M{"queue": queue}, "queue"), false},
		{"clear", "Очистить ожидающие задания по снимку", "Снимает с обработки только задания из core.processing.clear_preview того же поручения, которые остались в прежней версии и не захвачены обработчиками. snapshot_id обязателен. Исходные данные и готовые результаты сохраняются; новые и активные задания не затрагиваются. Повтор того же snapshot_id в течение суток возвращает прежний результат, не очищая новые задания. cleared — фактически снято; skipped — изменившиеся, активные или занятые; truncated — снимок не охватывал всю очередь. Не называй очередь полностью очищенной без повторного core.processing.status. Обычные правила владельца и согласования действуют.", toolObject(M{"snapshot_id": uuid}, "snapshot_id"), true},
		{"pause", "Приостановить или возобновить фоновую обработку", "Устанавливает paused=true для паузы, false для возобновления. Очередь сохраняется, уже выполняемые запросы заканчиваются. AI-чат остаётся доступен. Используй по поручению пользователя; очистка очереди сама по себе не означает просьбу поставить обработку на паузу.", toolObject(M{"paused": M{"type": "boolean"}}, "paused"), true},
		{"force", "Запустить отложенные повторы обработки сейчас", "Снимает задержки повторов анализа событий, проверки задач, резюме переписок и ожидающих запросов чата; сохраняет ограничения параллельности и активные задания. released — число снятых задержек, а не завершённых анализов. На паузе возвращает ошибку; не возобновляй фон без поручения. Для одного задания используй core.processing.prioritize.", toolObject(M{}), true},
	}
	out := []M{}
	for _, d := range defs {
		out = append(out, M{"id": "core.processing." + d.id, "name": d.name, "version": 1, "builtin": true, "tool": true, "llm_instructions": d.instructions, "parameters_schema": d.schema, "output_schema": toolResultSchema("core.processing." + d.id), "outputs": []string{"Далее"}, "side_effects": d.effect, "idempotent": !d.effect, "reads": []string{"context.proposed_action"}, "writes": []string{"context.tool_result"}, "icon": "/admin/assets/workflow-icons/core.review.svg"})
	}
	return out
}

// Priorities use the existing durable session store; they contain only internal
// IDs. Consuming a claim removes the hint, so it cannot affect future work.
func processingPrioritySQL(queue, id string) string {
	return `(SELECT updated_at FROM wf_sessions WHERE id='processing-priority:` + queue + `:'||` + id + `::text) DESC NULLS LAST,`
}
func (q *request) clearProcessingPriority(queue string, id any) {
	q.wfExec(`DELETE FROM wf_sessions WHERE id=$1`, "processing-priority:"+queue+":"+str(M{"id": id}, "id"))
}

var processingThreadPending = `stats.message_count>0 AND t.topic_summary_status<>'PROCESSING' AND
 (t.topic_summary_target_version IS DISTINCT FROM stats.expected_version OR
 t.topic_summary_target_count IS DISTINCT FROM stats.message_count OR
 (t.topic_summary_status='READY' AND stats.pending_messages) OR
 (t.topic_summary_status IN ('PENDING','FAILED') AND t.topic_summary_attempts<3) OR
 (t.topic_summary_status='CANCELLED' AND ` + threadCancelledNewDataSQL("t") + `))`

func processingQueueSQL(queue string) string {
	switch queue {
	case "events":
		return `SELECT e.id,e.subject AS title,e.source_id,CASE WHEN ` + processingActiveSQL("event", "e.id") + ` THEN 'PROCESSING' ELSE e.analysis_state END AS status,e.next_analysis_at AS next_at,
   e.analysis_error AS error,md5(concat_ws('|',e.updated_at::text,e.content_hash,e.analysis_state,e.next_analysis_at::text,e.analysis_result::text)) AS revision FROM communication_events e WHERE e.event_type<>'message'`
	case "task_extraction":
		return `SELECT e.id,e.subject AS title,e.source_id,
   CASE WHEN ` + processingActiveSQL("focused_tasks", "e.id") + ` THEN 'PROCESSING'
    ELSE e.analysis_result::jsonb->'task_extraction'->>'status' END AS status,
   e.analysis_result::jsonb->'task_extraction'->>'next_at' AS next_at,
   e.analysis_result::jsonb->'task_extraction'->>'error' AS error,md5(concat_ws('|',e.updated_at::text,e.content_hash,e.analysis_result::text)) AS revision
   FROM communication_events e WHERE e.analysis_state='COMPLETED' AND e.analysis_result::jsonb ? 'task_extraction'`
	case "thread_topics":
		return `SELECT t.id,t.title,t.source_id,CASE WHEN ` + processingActiveSQL("thread_topics", "t.id") + ` THEN 'PROCESSING' WHEN (` + processingThreadPending + `) THEN 'PENDING' ELSE t.topic_summary_status END AS status,
   t.topic_summary_retry_at AS next_at,t.topic_summary_error AS error,stats.expected_version,stats.message_count,` + threadQueueMessagesRevisionSQL("t") + ` AS message_revision,
   md5(concat_ws('|',t.updated_at::text,stats.expected_version,stats.message_count::text,stats.pending_messages::text,` + threadQueueMessagesRevisionSQL("t") + `)) AS revision
   FROM conversation_threads t CROSS JOIN LATERAL (` + threadSummaryStatisticsSQL + `) stats`
	case "contexts":
		return `SELECT c.meeting_id AS id,m.title,m.source_id,
   CASE WHEN ` + processingActiveSQL("meeting_context", "c.meeting_id") + ` THEN 'PROCESSING' WHEN c.status<>'PROCESSING' AND c.requested_at IS NOT NULL AND c.next_refresh_at<=now()
    AND m.ends_at>now() AND m.status<>'CANCELLED' THEN 'PENDING' ELSE c.status END AS status,
   c.next_refresh_at AS next_at,c.error,m.ends_at,m.status AS meeting_status,md5(concat_ws('|',c.updated_at::text,m.updated_at::text,c.requested_at::text,c.status,c.next_refresh_at::text,c.generation::text)) AS revision
   FROM meeting_contexts c JOIN meetings m ON m.id=c.meeting_id`
	}
	fail(422, "Неизвестная очередь обработки")
	return ""
}
func processingQueueTable(queue string) (string, string) {
	switch queue {
	case "events", "task_extraction":
		return "communication_events", "id"
	case "thread_topics":
		return "conversation_threads", "id"
	case "contexts":
		return "meeting_contexts", "meeting_id"
	}
	fail(422, "Неизвестная очередь обработки")
	return "", ""
}
func processingQueues(queue string) []string {
	if queue == "" || queue == "all" {
		return processingQueueNames
	}
	processingQueueSQL(queue)
	return []string{queue}
}
func (q *request) processingQueueStatus(args M) M {
	limit := int(num(args, "limit"))
	if limit == 0 {
		limit = 20
	}
	items := []M{}
	counts := M{}
	query := str(args, "query")
	for _, queue := range processingQueues(str(args, "queue")) {
		base := ` FROM (` + processingQueueSQL(queue) + `) work WHERE position(lower($1) in lower(coalesce(title,'')))>0`
		counts[queue] = q.one(`SELECT count(*) FILTER(WHERE status='PENDING') AS pending,count(*) FILTER(WHERE status='PROCESSING') AS processing,count(*) FILTER(WHERE status='FAILED') AS failed,count(*) FILTER(WHERE status='CANCELLED') AS cancelled,count(*) FILTER(WHERE status IN ('COMPLETED','READY','EMPTY')) AS completed,count(*) FILTER(WHERE status IN ('IGNORED','SKIPPED')) AS excluded,count(*) FILTER(WHERE status='NOT_REQUESTED') AS not_requested`+base, query)
		if len(items) > limit {
			continue
		}
		rows := q.rows(`SELECT *`+base+` AND ($2::boolean OR status IN ('PENDING','PROCESSING','FAILED')) ORDER BY `+processingPrioritySQL(queue, "work.id")+`work.id LIMIT $3`, query, boolean(args, "include_finished"), limit+1-len(items))
		for _, row := range rows {
			row["queue"] = queue
			items = append(items, pick(row, "queue", "id", "title", "source_id", "status", "next_at", "error"))
		}
	}
	truncated := len(items) > limit
	if truncated {
		items = items[:limit]
	}
	llm := q.one(`SELECT count(*) FILTER(WHERE phase='waiting') AS waiting,count(*) FILTER(WHERE phase='running') AS running
 FROM llm_recent_requests WHERE outcome='pending' AND lease_until>now()`)
	return M{"checked_at": q.now(), "paused": q.processingPaused(), "queues": counts, "items": items, "truncated": truncated, "llm": llm, "complete": true}
}
func (q *request) lockProcessingItem(queue, id string) bool {
	table, key := processingQueueTable(queue)
	return len(q.rows(`SELECT `+key+` FROM `+table+` WHERE `+key+`=$1 FOR UPDATE SKIP LOCKED`, id)) > 0
}
func (q *request) prioritizeProcessing(queue, id string) M {
	if !validUUID(id) {
		fail(422, "Некорректный идентификатор задания")
	}
	rows := q.rows(`SELECT * FROM (`+processingQueueSQL(queue)+`) work WHERE id=$1`, id)
	if len(rows) == 0 {
		fail(404, "Задание обработки не найдено")
	}
	result := M{"queue": queue, "id": id, "started": false, "paused": q.processingPaused()}
	if !q.lockProcessingItem(queue, id) {
		result["status"] = "busy"
		return result
	}
	row := q.one(`SELECT * FROM (`+processingQueueSQL(queue)+`) work WHERE id=$1`, id)
	state := str(row, "status")
	if state == "PROCESSING" {
		result["status"] = "running"
		return result
	}
	if state != "PENDING" && state != "FAILED" && state != "CANCELLED" {
		result["status"] = "unchanged"
		return result
	}
	switch queue {
	case "events":
		event := q.get("communication_events", id)
		if validUUID(str(event, "wf_run_id")) {
			for _, run := range q.wfRows(`SELECT * FROM wf_runs WHERE object_type='event' AND object_id=$2 AND state='FAILED'
    AND event_key=(SELECT event_key FROM wf_runs WHERE id=$1) ORDER BY id FOR UPDATE`, event["wf_run_id"], id) {
				q.workflowResume(run)
			}
		}
		q.exec(`UPDATE communication_events SET analysis_state='PENDING',analysis_attempts=0,analysis_error=NULL,next_analysis_at=NULL,updated_at=now() WHERE id=$1`, id)
	case "task_extraction":
		q.exec(`UPDATE communication_events SET analysis_result=jsonb_set(analysis_result::jsonb,'{task_extraction}',
   (analysis_result::jsonb->'task_extraction')-'next_at'-'error'||'{"status":"PENDING","attempts":0}'::jsonb),updated_at=now() WHERE id=$1`, id)
	case "thread_topics":
		if num(row, "message_count") == 0 {
			fail(409, "Нет доступных сообщений для резюме переписки")
		}
		q.exec(`UPDATE conversation_threads SET topic_summary_status='PENDING',topic_summary_retry_at=NULL,topic_summary_attempts=0,topic_summary_error=NULL,updated_at=now() WHERE id=$1`, id)
	case "contexts":
		if str(row, "meeting_status") == "CANCELLED" || !processingTimeAfterNow(row["ends_at"]) {
			fail(409, "Встреча уже завершена или отменена")
		}
		q.exec(`UPDATE meeting_contexts SET status='PENDING',requested_at=now(),next_refresh_at=NULL,error=NULL,updated_at=now() WHERE meeting_id=$1`, id)
	}
	q.wfExec(`INSERT INTO wf_sessions(id,view,updated_at) VALUES($1,$2,clock_timestamp()) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=clock_timestamp()`, "processing-priority:"+queue+":"+id, workflowJSON(M{"queue": queue, "id": id}))
	q.exec(`SELECT pg_notify('improver_processing_wake','')`)
	q.exec(`SELECT pg_notify('improver_changes','status')`)
	result["status"] = "prioritized"
	return result
}

func processingSnapshotOwner(run M) string {
	return str(run, "object_type") + ":" + str(run, "object_id")
}
func (q *request) processingClearPreview(queue string, run M) M {
	rows := []M{}
	counts := M{}
	total := 0
	for _, kind := range processingQueues(queue) {
		base := ` FROM (` + processingQueueSQL(kind) + `) work WHERE status='PENDING'`
		if len(rows) >= 1000 {
			count := int(num(q.one(`SELECT count(*) AS n`+base), "n"))
			counts[kind] = count
			total += count
			continue
		}
		selected := q.rows(`SELECT *,count(*) OVER() AS total`+base+` ORDER BY id LIMIT $1`, 1000-len(rows))
		count := 0
		if len(selected) > 0 {
			count = int(num(selected[0], "total"))
		}
		counts[kind] = count
		total += count
		for _, row := range selected {
			row["queue"] = kind
			rows = append(rows, pick(row, "queue", "id", "revision"))
		}
	}
	id := newID()
	plan := M{"owner": processingSnapshotOwner(run), "queue": queue, "items": rows, "expires_at": time.Now().Add(15 * time.Minute), "truncated": total > len(rows)}
	q.wfExec(`DELETE FROM wf_sessions WHERE id LIKE 'processing-clear:%' AND updated_at<now()-interval '1 day'`)
	q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2)`, "processing-clear:"+id, workflowJSON(plan))
	return M{"status": "preview", "snapshot_id": id, "queues": counts, "selected": len(rows), "total": total, "truncated": total > len(rows), "expires_at": plan["expires_at"], "active_jobs_preserved": true, "source_data_preserved": true}
}
func (q *request) processingClear(id string, run M) M {
	if !validUUID(id) {
		fail(422, "Некорректный идентификатор снимка")
	}
	saved := q.wfRows(`SELECT * FROM wf_sessions WHERE id=$1 FOR UPDATE`, "processing-clear:"+id)
	if len(saved) == 0 {
		fail(404, "Снимок очистки не найден; запросите новый предпросмотр")
	}
	plan := obj(saved[0], "view")
	if str(plan, "owner") != processingSnapshotOwner(run) {
		fail(409, "Снимок относится к другому поручению")
	}
	if len(obj(plan, "result")) > 0 {
		return obj(plan, "result")
	}
	if !processingTimeAfterNow(plan["expires_at"]) {
		fail(409, "Снимок очистки устарел; запросите новый предпросмотр")
	}
	cleared, skipped := 0, 0
	counts := M{}
	for _, entry := range workflowRecords(plan["items"]) {
		queue, itemID := str(entry, "queue"), str(entry, "id")
		if !q.lockProcessingItem(queue, itemID) {
			skipped++
			continue
		}
		rows := q.rows(`SELECT * FROM (`+processingQueueSQL(queue)+`) work WHERE id=$1 AND status='PENDING'`, itemID)
		if len(rows) == 0 || str(rows[0], "revision") != str(entry, "revision") {
			skipped++
			continue
		}
		row := rows[0]
		switch queue {
		case "events":
			q.exec(`UPDATE communication_events SET analysis_state='CANCELLED',analysis_error='Снято с очереди пользователем',next_analysis_at=NULL,updated_at=now() WHERE id=$1`, itemID)
		case "task_extraction":
			q.exec(`UPDATE communication_events SET analysis_result=jsonb_set(analysis_result::jsonb,'{task_extraction}',
    (analysis_result::jsonb->'task_extraction')-'next_at'||'{"status":"CANCELLED","error":"Снято с очереди пользователем"}'::jsonb),updated_at=now() WHERE id=$1`, itemID)
		case "thread_topics":
			q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=now()`, "processing-cancel:thread_topics:"+itemID, workflowJSON(M{"message_revision": row["message_revision"]}))
			q.exec(`UPDATE communication_events e SET analysis_state='CANCELLED',analysis_error='Снято с очереди пользователем',next_analysis_at=NULL,updated_at=now() FROM conversation_threads t WHERE t.id=$1 AND e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND e.event_type='message' AND e.analysis_state='PENDING' AND `+visibleEvent+` AND e.id IN (SELECT locked.id FROM communication_events locked WHERE locked.id=e.id FOR UPDATE SKIP LOCKED)`, itemID)
			q.exec(`UPDATE conversation_threads SET topic_summary_status='CANCELLED',topic_summary_target_version=$2,topic_summary_target_count=$3,
    topic_summary_error='Снято с очереди пользователем',topic_summary_retry_at=NULL,updated_at=now() WHERE id=$1`, itemID, row["expected_version"], row["message_count"])
		case "contexts":
			q.exec(`UPDATE meeting_contexts SET status='CANCELLED',requested_at=NULL,next_refresh_at=NULL,notify_after=NULL,error=NULL,updated_at=now() WHERE meeting_id=$1`, itemID)
		}
		q.clearProcessingPriority(queue, itemID)
		cleared++
		counts[queue] = num(counts, queue) + 1
	}
	result := M{"status": "cleared", "snapshot_id": id, "cleared": cleared, "skipped": skipped, "queues": counts, "truncated": boolean(plan, "truncated"), "active_jobs_preserved": true, "source_data_preserved": true}
	plan["result"] = result
	q.wfExec(`UPDATE wf_sessions SET view=$2,updated_at=now() WHERE id=$1`, "processing-clear:"+id, workflowJSON(plan))
	q.exec(`SELECT pg_notify('improver_processing_wake','')`)
	q.exec(`SELECT pg_notify('improver_changes','status')`)
	return result
}
func (q *request) executeProcessingTool(n workflowNode, env, step, run M) (string, []int) {
	args := workflowNodeParameters(n)
	for key, value := range args {
		args[key] = workflowParameter(value, env)
	}
	var descriptor M
	for _, c := range processingToolComponents() {
		if c["id"] == n.Type {
			descriptor = c
			break
		}
	}
	if descriptor == nil || !workflowValidateSchema(obj(descriptor, "parameters_schema"), args) {
		fail(422, "Аргументы инструмента очереди не соответствуют контракту")
	}
	for _, key := range []string{"id", "snapshot_id"} {
		if args[key] != nil && !validUUID(str(args, key)) {
			fail(422, "Некорректный идентификатор задания или снимка")
		}
	}
	n.Parameters = args
	if boolean(descriptor, "side_effects") && !q.workflowInternalToolApproved(n, env, step, run) {
		return "WAITING_REVIEW", []int{}
	}
	result := M{}
	if run["mode"] == "simulation" {
		result = M{"status": "simulated", "changed": false}
	} else {
		switch strings.TrimPrefix(n.Type, "core.processing.") {
		case "status":
			result = q.processingQueueStatus(args)
		case "prioritize":
			result = q.prioritizeProcessing(str(args, "queue"), str(args, "id"))
		case "clear_preview":
			result = q.processingClearPreview(str(args, "queue"), run)
		case "clear":
			result = q.processingClear(str(args, "snapshot_id"), run)
		case "pause":
			result = q.setProcessingPause(boolean(args, "paused"))
		case "force":
			result = q.forceLLMProcessing()
		}
	}
	obj(env, "context")["tool_result"] = result
	return "COMPLETED", []int{0}
}

func processingTimeAfterNow(value any) bool {
	t := timestamp(value)
	return t != nil && t.After(time.Now())
}

func processingActiveSQL(kind, id string) string {
	return `EXISTS(SELECT 1 FROM wf_runs w WHERE w.mode='live' AND w.object_type='` + kind + `' AND w.object_id=` + id + `::text AND w.state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED'))`
}

func threadQueueMessagesRevisionSQL(alias string) string {
	return `(SELECT md5(coalesce(string_agg(e.id::text,',' ORDER BY e.id),'')) FROM communication_events e
 WHERE e.source_id=` + alias + `.source_id AND e.thread_external_id=` + alias + `.thread_external_id AND e.event_type='message' AND ` + visibleEvent + `)`
}
func threadCancelledNewDataSQL(alias string) string {
	return `EXISTS(SELECT 1 FROM wf_sessions cancelled WHERE cancelled.id='processing-cancel:thread_topics:'||` + alias + `.id::text
 AND cancelled.view->>'message_revision' IS DISTINCT FROM ` + threadQueueMessagesRevisionSQL(alias) + `)`
}
