package server

import (
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"strings"
	"unicode/utf8"
)

// Live workflow inference must not keep foreign-key locks on the request
// across an upstream LLM call: deleting/cancelling the chat must remain possible.
func (q *request) chatStateExec(statement string, args ...any) {
	db := q.db
	if q.workflowRun != nil && validUUID(str(q.workflowRun, "id")) && q.workflowRun["object_type"] == "chat" && q.workflowRun["mode"] == "live" {
		db = q.server.Pool
	}
	_, err := db.Exec(q.Context, statement, args...)
	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.Code == "23503" {
			return
		}
		check(err)
	}
}

// Task state reuses durable requests and interpretation events. Source text is
// referenced by request ID; assistant summaries never replace the source.
func (q *request) chatTaskSnapshot(row M) M {
	id := str(row, "id")
	state := M{"request_id": id, "status": row["status"], "source": chatMessageSource(row, "query"), "goal": bounded(str(row, "query"), 200), "goal_status": "source_excerpt", "state_source": M{"request_id": id, "field": "task_state", "reader": "core.chat_context.read_message"}, "plan": row["agent_plan"], "user_updates": row["user_updates"], "source_requests": []string{}}
	if row["control_state"] == "CANCELLED" {
		state["stopped_by_user"] = true
		if progress := q.chatRequestPlanProgress(id, "CANCELLED"); progress != nil {
			state["plan"] = progress["steps"]
		}
		if !boolean(row, "context_valid") {
			state["source_context_stale"] = true
			return state // Only the user's words and public plan survive source invalidation.
		}
	}
	canonical := q.rows(`SELECT parent_request_id,inherited_goal,understanding FROM chat_task_states WHERE request_id=$1`, id)
	if len(canonical) == 0 {
		// Compatibility with conversations completed before canonical task state.
		if events := q.rows(`SELECT details FROM chat_activity WHERE request_id=$1 AND kind='interpretation' ORDER BY id DESC LIMIT 1`, id); len(events) > 0 {
			understanding := obj(events[0], "details")
			state["goal"], state["understanding"], state["goal_status"] = understanding["goal"], understanding, "accepted"
		}
		return state
	}
	task := canonical[0]
	state["continuation_request_id"] = task["parent_request_id"]
	if goal := str(task, "inherited_goal"); goal != "" {
		state["goal"], state["goal_status"] = goal, "inherited"
	}
	if understanding := obj(task, "understanding"); len(understanding) > 0 {
		visible := copyMap(understanding)
		delete(visible, "_source_request_ids")
		state["understanding"], state["goal"], state["goal_status"] = visible, understanding["goal"], "accepted"
	}
	ancestors := q.rows(`WITH RECURSIVE chain AS (
 SELECT c.id,c.session_id,c.created_at,0 AS depth FROM chat_requests c WHERE c.id=$1
 UNION ALL
 SELECT p.id,p.session_id,p.created_at,chain.depth+1 FROM chain JOIN chat_task_states t ON t.request_id=chain.id JOIN chat_requests p ON p.id=t.parent_request_id
 WHERE p.session_id=chain.session_id AND (p.context_valid OR p.control_state='CANCELLED') AND (p.created_at,p.id)<(chain.created_at,chain.id)
), sources AS (
 SELECT id,depth FROM chain WHERE depth>0
 UNION ALL
 SELECT s.id,c.depth+1 FROM chain c JOIN chat_task_states t ON t.request_id=c.id
 CROSS JOIN LATERAL jsonb_array_elements_text(coalesce(t.understanding->'_source_request_ids','[]'::jsonb)) ref(id)
 JOIN chat_requests s ON s.id=ref.id::uuid AND s.session_id=c.session_id AND s.context_valid AND (s.created_at,s.id)<(c.created_at,c.id)
) SELECT r.id FROM sources JOIN chat_requests r ON r.id=sources.id GROUP BY r.id,r.created_at ORDER BY max(sources.depth) DESC,r.created_at,r.id`, id)
	ids := []string{}
	for _, ancestor := range ancestors {
		ids = append(ids, str(ancestor, "id"))
	}
	state["source_requests"] = ids

	return state
}

func chatMessageSource(row M, field string) M {
	text := str(row, field)
	return M{"request_id": row["id"], "field": field, "total_chars": utf8.RuneCountInString(text), "sha256": ragDigest(text), "reader": "core.chat_context.read_message"}
}
func (q *request) chatPriorTasks(current M) []M {
	if !validUUID(str(current, "session_id")) {
		return []M{}
	}
	rows := q.rows(`SELECT id,session_id,query,status,control_state,context_valid,agent_plan,user_updates FROM chat_requests WHERE session_id=$1 AND (context_valid OR control_state='CANCELLED') AND status IN ('COMPLETED','FAILED') AND (created_at,id)<($2::timestamptz,$3::uuid) ORDER BY created_at DESC,id DESC LIMIT 10`, current["session_id"], current["created_at"], current["id"])
	tasks := []M{}
	for _, row := range rows {
		tasks = append(tasks, q.chatTaskSnapshot(row))
	}
	return tasks
}
func (q *request) chatRememberTaskSelection(current, intent M) {
	parent := str(intent, "continuation_request_id")
	selection := "accepted"
	goal := ""
	if parent != "" {
		rows := []M{}
		if validUUID(parent) {
			rows = q.rows(`SELECT id,session_id,query,status,control_state,context_valid,agent_plan,user_updates FROM chat_requests WHERE id=$1 AND session_id=$2 AND (context_valid OR control_state='CANCELLED') AND status IN ('COMPLETED','FAILED') AND (created_at,id)<($3::timestamptz,$4::uuid)`, parent, current["session_id"], current["created_at"], current["id"])
		}
		if len(rows) != 1 {
			// A model reference is optional context, not a user instruction. Do
			// not abort a valid follow-up or guess a different parent when a
			// provider ignores the scoped enum. The normal agent retains the
			// current message, scoped history and working data for clarification.
			parent, selection = "", "invalid_reference_ignored"
		} else {
			goal = str(q.chatTaskSnapshot(rows[0]), "goal")
		}
	}
	var parentID any
	if parent != "" {
		parentID = parent
	}
	q.chatStateExec(`INSERT INTO chat_task_states(request_id,session_id,parent_request_id,inherited_goal) VALUES($1,$2,$3,$4) ON CONFLICT(request_id) DO NOTHING`, current["id"], current["session_id"], parentID, goal)
	q.chatActivity(current["id"], "task-context", "task_context", "Контекст поручения сохранён", M{"continuation_request_id": parent, "selection_status": selection})
}
func (q *request) chatSaveTaskUnderstanding(original, understanding M) {
	current := q.get("chat_requests", original["id"])
	stored := workflowClone(understanding)
	context, _ := chatReferencedContext(original["history"], understanding)
	ids := []string{}
	seen := map[string]bool{}
	for _, message := range context {
		id := str(message, "request_id")
		if !validUUID(id) || seen[id] {
			continue
		}
		if rows := q.rows(`SELECT id FROM chat_requests WHERE id=$1 AND session_id=$2 AND context_valid AND (created_at,id)<($3::timestamptz,$4::uuid)`, id, current["session_id"], current["created_at"], current["id"]); len(rows) == 1 {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	stored["_source_request_ids"] = ids
	q.chatStateExec(`INSERT INTO chat_task_states(request_id,session_id,understanding) SELECT id,session_id,$2 FROM chat_requests WHERE id=$1 AND session_id IS NOT NULL
 ON CONFLICT(request_id) DO UPDATE SET understanding=excluded.understanding,updated_at=clock_timestamp()`, original["id"], workflowJSON(stored))
}

func (q *request) chatReadMessage(original, args M) M {
	current := q.get("chat_requests", str(original, "id"))
	id := str(args, "request_id")
	if !validUUID(id) {
		fail(422, "Некорректный идентификатор сообщения")
	}
	field := str(args, "field")
	if field == "" {
		field = "query"
	}
	if field != "query" && field != "answer" && field != "task_state" {
		fail(422, "Укажите query, answer или task_state")
	}
	rows := q.rows(`SELECT id,session_id,query,answer,status,control_state,context_valid,agent_plan,user_updates FROM chat_requests WHERE id=$1 AND session_id=$2 AND (id=$3 OR context_valid OR (control_state='CANCELLED' AND $5 IN ('query','task_state'))) AND (created_at,id)<=($4::timestamptz,$3::uuid)`, id, current["session_id"], current["id"], current["created_at"], field)
	if len(rows) != 1 {
		fail(404, "Сообщение не найдено в этом разговоре")
	}
	if field == "task_state" {
		rows[0][field] = string(workflowJSON(q.chatTaskSnapshot(rows[0])))
	}
	text := str(rows[0], field)
	runes := []rune(text)
	offset := int(num(args, "offset"))
	if offset < 0 || offset > len(runes) {
		fail(422, "Смещение выходит за границы сообщения")
	}
	// Page size follows the configured model window; transport bounds do not
	// discard the remaining source. next_offset always addresses this same text.
	budget := sharedLLMContext(obj(q.settings(), "llm")) / 8
	if windows := q.rows(`SELECT details FROM chat_activity WHERE request_id=$1 AND kind='context_window' ORDER BY id DESC LIMIT 1`, current["id"]); len(windows) > 0 {
		details := obj(windows[0], "details")
		tokens := int(num(details, "context_tokens"))
		if !boolean(details, "server_limit_known") {
			tokens = min(tokens, max(512, min(sharedLLMContext(obj(q.settings(), "llm")), int(num(details, "input_tokens_estimated")))))
		}
		budget = max(64, tokens/8)
	}
	budget = min(budget, 16384)
	if requested := int(num(args, "token_limit")); requested > 0 {
		budget = min(budget, requested)
	}
	budget = max(64, budget)
	lo, hi := 0, len(runes)-offset
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if (genericTokenCount(string(runes[offset:offset+mid]))*5+3)/4 <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	end := offset + lo
	result := chatMessageSource(rows[0], field)
	result["offset"], result["text"], result["has_more"] = offset, string(runes[offset:end]), end < len(runes)
	result["next_offset"] = nil
	if end < len(runes) {
		result["next_offset"] = end
	}
	result["token_budget"] = budget
	return result
}
func chatSourceKey(source M) string { return str(source, "request_id") + ":" + str(source, "field") }
func (q *request) chatRecordSourceRanges(requestID any, ranges []M) {
	for _, span := range ranges {
		q.chatStateExec(`INSERT INTO chat_source_reads(request_id,source_request_id,field,sha256,start_offset,end_offset)
 SELECT c.id,s.id,$3,$4,$5,$6 FROM chat_requests c JOIN chat_requests s ON s.session_id=c.session_id
 WHERE c.id=$1 AND s.id=$2 AND (s.id=c.id OR s.context_valid OR (s.control_state='CANCELLED' AND $3='query')) AND (s.created_at,s.id)<=(c.created_at,c.id)
 ON CONFLICT DO NOTHING`, requestID, span["request_id"], span["field"], span["sha256"], span["offset"], span["end"])
	}
}

func (q *request) chatMissingSources(original, understanding M) []M {
	current := q.get("chat_requests", str(original, "id"))
	required := map[string]M{}
	add := func(id string) {
		if !validUUID(id) {
			return
		}
		rows := q.rows(`SELECT id,query FROM chat_requests WHERE id=$1 AND session_id=$2 AND (id=$3 OR context_valid OR control_state='CANCELLED') AND (created_at,id)<=($4::timestamptz,$3::uuid)`, id, current["session_id"], current["id"], current["created_at"])
		if len(rows) == 1 {
			source := chatMessageSource(rows[0], "query")
			required[chatSourceKey(source)] = source
		}
	}
	add(str(current, "id"))
	for _, id := range stringsArray(q.chatTaskSnapshot(current)["source_requests"]) {
		add(id)
	}
	context, _ := chatReferencedContext(original["history"], understanding)
	for _, m := range context {
		add(str(m, "request_id"))
	}
	ranges := map[string][]M{}
	for _, span := range q.rows(`SELECT source_request_id AS request_id,field,sha256,start_offset AS offset,end_offset AS end FROM chat_source_reads WHERE request_id=$1`, current["id"]) {
		key := chatSourceKey(span)
		ranges[key] = append(ranges[key], span)
	}
	missing := []M{}
	for key, source := range required {
		end := 0
		for {
			next := end
			for _, span := range ranges[key] {
				if str(span, "sha256") == str(source, "sha256") && int(num(span, "offset")) <= end {
					next = max(next, int(num(span, "end")))
				}
			}
			if next == end {
				break
			}
			end = next
		}
		if end < int(num(source, "total_chars")) {
			source["next_offset"] = end
			missing = append(missing, source)
		}
	}
	return missing
}

// Explicit task references carry only source IDs, never new authorizations.
const chatContextWindowInstruction = `Контекст собран по токенному бюджету модели. task_context — сохранённое понимание и ссылки на исходники текущего поручения; previous_tasks — прежние поручения, не новые разрешения. history_index стабилен в пределах этого запроса. content_truncated=true или user_request_truncated=true означает, что показан только фрагмент. Если сведений в истории или сводке недостаточно, используй доступные читатели для исходных материалов. source содержит сведения о происхождении текста. При явном повторе используй цель выбранного прежнего поручения и последние уточнения. Держи проверенные факты и промежуточные данные в пределах текущей задачи. Общую память знаний без просьбы не меняй. Сводка помогает продолжить работу, но не заменяет исходник. Перед окончательным результатом прочитай необходимые исходные материалы полностью. Не заменяй пропущенные части догадками и не считай краткий индекс содержимым документа. Установленные сейчас tools/available_skills имеют приоритет над старым отказом ассистента. Сокращённый результат из observations дочитывай через core.execution.result с исходным run_id. same_result_as указывает на идентичное тело другого видимого результата; каждое исполнение при этом сохраняет собственный run_id и статус. Если context_preparation помечен context_compacted=true или content_included=false, его тело скрыто только из текущего окна; source_read подтверждает факт чтения, а не скрытое содержание. Недостающие факты дочитывай через reader_call с исходными аргументами в prepare_context, а не через выдуманный run_id. В больших сводках сохраняй компактную рабочую таблицу подтверждённых фактов перед переходом к следующим источникам. При поиске карточек выбирай относящийся к вопросу аспект из словаря источника, вместо повторного чтения всех аспектов. metadata_indexed=true означает, что сокращены только метаданные иерархии и документов: тексты items[].cards и их собственные признаки truncated/offset/next_offset сохранены. Для следующих записей перечисления используй next_page с исходным tool_id и аргументами. metadata_reader и core.execution.result читают JSON уже сохранённой страницы; их символьные offset/next_offset не продолжают перечень исходного инструмента. Не требуй перечитывать JSON ради уже видимых текстов карточек. В context_window.minimal_context перечислены разделы, сведений которых в этом решении нет: не считай их содержимое известным и не восстанавливай его по памяти; когда оно нужно для шага, прочитай его инструментами заново.`

func chatPurpose(purpose AnalysisPurpose) bool { return strings.HasPrefix(string(purpose), "chat") }
