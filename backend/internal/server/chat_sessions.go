package server

import (
	"fmt"
)

func (q *request) chatSession(id string) M {
	textField(M{"id": id}, "id", 36, 36, true)
	return q.chatSessionObjectTitle(q.one("SELECT s.*,(SELECT count(*) FROM chat_requests r WHERE r.session_id=s.id AND "+unreadChatResult+") AS unread_count FROM chat_sessions s WHERE s.id::text=$1 AND s.context_type<>'mcp'", id))
}

// Resolve the object's current title for existing and newly created sessions.
// Reading only the title avoids loading transcripts for the session selector.
func (q *request) chatSessionObjectTitle(session M) M {
	if session["unread_count"] == nil {
		session["unread_count"] = 0
	}
	table := map[string]string{"task": "tasks", "delegation": "delegations", "result": "meeting_results", "thread": "conversation_threads"}[str(session, "context_type")]
	if table != "" && validUUID(str(session, "context_id")) {
		query := "SELECT title FROM " + table + " WHERE id=$1"
		if table == "tasks" {
			// Merge flattens all absorbed members onto the current primary.
			query = "SELECT coalesce(p.title,t.title) AS title FROM tasks t LEFT JOIN tasks p ON p.id=t.merged_into_id WHERE t.id=$1"
		}
		rows := q.rows(query, session["context_id"])
		if len(rows) > 0 && str(rows[0], "title") != "" {
			session["title"] = bounded(str(rows[0], "title"), 200)
		}
	}
	return session
}

func (q *request) deleteChatSession(id string) {
	q.exec(`DELETE FROM wf_sessions WHERE id IN(SELECT 'chat-skill-selection:'||id::text FROM chat_requests WHERE session_id=$1)`, id)
	q.exec(`DELETE FROM wf_sessions WHERE id IN(SELECT 'chat-tools-offered:'||id::text FROM chat_requests WHERE session_id=$1)`, id)
	for _, run := range q.wfRows(`SELECT r.* FROM wf_runs r WHERE r.object_type='chat' AND r.object_id IN (SELECT id::text FROM chat_requests WHERE session_id=$1) AND r.parent_id IS NULL AND r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') ORDER BY r.created_at,r.id FOR UPDATE`, id) {
		q.workflowCancel(run, true)
	}
	// Completed tool runs also contain private inputs/outputs. Release their
	// file references and remove that conversation's execution snapshots.
	owned := `WITH RECURSIVE owned AS (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id IN (SELECT id::text FROM chat_requests WHERE session_id=$1) UNION SELECT r.id FROM wf_runs r JOIN owned o ON r.parent_id=o.id)`
	q.exec(owned+" DELETE FROM wf_sessions WHERE run_id IN(SELECT id FROM owned)", id)
	q.exec(owned+" DELETE FROM wf_runs WHERE id IN(SELECT id FROM owned)", id)
	// Revision snapshots reference requests and working values. Release preview
	// bindings and revisions before their session cascades those parent rows.
	q.exec(`DELETE FROM chat_artifact_previews p USING chat_artifacts a WHERE a.session_id=$1 AND (p.artifact_id=a.id OR p.image_artifact_id=a.id)`, id)
	q.exec("DELETE FROM chat_artifacts WHERE session_id=$1", id)
	q.exec("DELETE FROM chat_sessions WHERE id=$1", id)
	q.server.chatCompactionChecked.Delete(id)
}

func (q *request) chatSessionHistory(request M) []any {
	history := []any{}
	rows := q.rows(`SELECT id,query,answer,attachments,control_state,user_updates FROM chat_requests WHERE session_id=$1
  AND ((status='COMPLETED' AND context_valid) OR (status='FAILED' AND control_state='CANCELLED'))
  AND (created_at,id)<($2::timestamptz,$3::uuid)
  ORDER BY created_at DESC,id DESC LIMIT 10`, request["session_id"], request["created_at"], request["id"])
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		history = append(history, map[string]any{"role": "user", "request_id": row["id"], "source": chatMessageSource(row, "query"), "content": str(row, "query") + chatAttachmentHistory(row)})
		if row["control_state"] == "CANCELLED" {
			for _, update := range workflowRecords(row["user_updates"]) {
				if text := str(update, "text"); text != "" {
					history = append(history, M{"role": "user", "request_id": row["id"], "content": text})
				}
			}
			text := "Пользователь остановил выполнение поручения."
			if plan := q.chatRequestPlanProgress(row["id"], "CANCELLED"); plan != nil {
				text += " Состояние шагов на момент остановки: " + string(workflowJSON(plan["steps"]))
			}
			history = append(history, M{"role": "assistant", "request_id": row["id"], "content": text})
			continue
		}
		if answer := stripSemanticSearchWarning(str(row, "answer")); answer != "" {
			history = append(history, map[string]any{"role": "assistant", "request_id": row["id"], "source": chatMessageSource(row, "answer"), "content": answer})
		}
	}
	return history
}

// A draft and its export are two views of the same resource. Keep them
// together across turns even if the model's textual history was compacted.
func (q *request) chatPriorToolResources(request M) []M {
	if !validUUID(str(request, "session_id")) {
		return nil
	}
	return q.wfRows(`WITH receipts AS (
	 SELECT s.output#>>'{context,tool_result,resource_id}' AS resource_id,
	        r.graph#>>'{nodes,1,parameters,resource_id}' AS input_resource_id,
	        r.graph#>>'{nodes,1,type}' AS tool_id, c.id AS request_id,
	        s.output#>>'{context,tool_result,status}' AS status,
	        s.output#>'{context,tool_result,slides_count}' AS slides_count,
	        s.updated_at, s.id
	 FROM chat_requests c
	 JOIN wf_runs r ON r.object_type='chat' AND r.object_id=c.id::text
	 JOIN wf_runs p ON p.id=r.parent_id AND p.definition_id='builtin.chat' AND p.parent_id IS NULL
	 JOIN wf_steps s ON s.run_id=r.id AND s.node_id='step-1' AND s.state='COMPLETED'
	 WHERE c.session_id=$1 AND (c.created_at,c.id)<($2::timestamptz,$3::uuid)
	   AND r.mode='live' AND (c.context_valid OR c.control_state='CANCELLED')
	   AND jsonb_typeof(s.output#>'{context,tool_result,resource_id}')='string'
	), drafts AS (
	 SELECT DISTINCT ON (resource_id) * FROM receipts
	 WHERE input_resource_id IS NULL
	 ORDER BY resource_id, updated_at DESC, id DESC
	), exports AS (
	 SELECT DISTINCT ON (r.resource_id) r.resource_id, r.tool_id, r.request_id, r.updated_at,
	        jsonb_build_object('id',f.id,'filename',f.filename,'media_type',f.media_type,
	          'download_url','/api/v1/files/'||f.id::text||'/download') AS saved_file
	 FROM receipts r JOIN plugin_files f ON f.operation_id=r.id AND f.deleted_at IS NULL
	 WHERE r.status='saved' AND r.input_resource_id=r.resource_id
	 ORDER BY r.resource_id, r.updated_at DESC, r.id DESC
	)
	SELECT d.resource_id, d.tool_id, COALESCE(e.request_id,d.request_id) AS request_id,
	       CASE WHEN e.saved_file IS NOT NULL THEN 'saved' ELSE d.status END AS status,
	       d.slides_count, e.tool_id AS export_tool_id, e.saved_file,
	       CASE WHEN current_file.id<>v.file_id THEN jsonb_build_object(
	         'id',current_file.id,'filename',current_file.filename,'media_type',current_file.media_type,
	         'revision',editor.revision,'download_url','/api/v1/files/'||current_file.id::text||'/download')
	       END AS current_source_file
	FROM drafts d LEFT JOIN exports e ON e.resource_id=d.resource_id
	LEFT JOIN plugin_editor_versions v ON v.file_id=(e.saved_file->>'id')::uuid
	LEFT JOIN plugin_editor_documents editor ON editor.id=v.document_id
	LEFT JOIN plugin_files current_file ON current_file.id=editor.current_file_id AND current_file.deleted_at IS NULL
	ORDER BY GREATEST(d.updated_at,e.updated_at) DESC, d.id DESC LIMIT 20`, request["session_id"], request["created_at"], request["id"])
}

func (q *request) chatScopeSQL(scope string, args []any) (string, []any) {
	if scope == "" {
		return "", args
	}
	if scope == "all" {
		return " AND all_projects", args
	}
	ids := []string{}
	if scope != "common" {
		q.memoryProject(scope)
		ids = []string{scope}
	}
	args = append(args, ids)
	return fmt.Sprintf(" AND NOT all_projects AND tag_ids::jsonb=to_jsonb($%d::text[])", len(args)), args
}

func (s *Server) chatSessionRoutes() {
	s.chatSkillRoutes()
	s.chatExecutionRoutes()
	s.chatUnreadRoutes()
	s.route("POST /api/v1/chat/sessions/reset", true, func(q *request) any {
		body := q.body()
		textField(body, "context_type", 1, 20, true)
		enum(body, "context_type", "result", "task", "delegation", "review", "thread")
		textField(body, "context_id", 36, 36, true)
		kind, id := str(body, "context_type"), str(body, "context_id")
		q.chatObject(kind, id)
		for _, session := range q.rows(`SELECT id FROM chat_sessions WHERE context_type=$1 AND context_id=$2 ORDER BY created_at,id`, kind, id) {
			q.deleteChatSession(str(session, "id"))
		}
		row := q.insert("chat_sessions", M{"title": "Чат по объекту", "context_type": kind, "context_id": id})
		return project("ChatSessionRead", q.chatSessionObjectTitle(row))
	})
	s.route("POST /api/v1/chat/sessions", true, func(q *request) any { return project("ChatSessionRead", q.createChatSession(q.body())) })
	s.route("GET /api/v1/chat/sessions", false, func(q *request) any {
		args := []any{q.paramInt("limit", 100, 1, 500)}
		predicate, args := q.chatScopeSQL(q.r.URL.Query().Get("scope"), args)
		kind, id := q.r.URL.Query().Get("context_type"), q.r.URL.Query().Get("context_id")
		q.chatObject(kind, id)
		if kind != "" || q.r.URL.Query().Get("include_objects") != "true" {
			args = append(args, kind, id)
			predicate += fmt.Sprintf(" AND context_type=$%d AND ($%d='' OR context_id::text=$%d)", len(args)-1, len(args), len(args))
		}
		rows := q.rows("SELECT s.*,(SELECT count(*) FROM chat_requests r WHERE r.session_id=s.id) AS message_count,(SELECT count(*) FROM chat_requests r WHERE r.session_id=s.id AND "+unreadChatResult+") AS unread_count FROM chat_sessions s WHERE s.context_type<>'mcp'"+predicate+" ORDER BY updated_at DESC,id DESC LIMIT $1", args...)
		result := []M{}
		for _, row := range rows {
			result = append(result, project("ChatSessionRead", q.chatSessionObjectTitle(row)))
		}
		return result
	})
	s.route("GET /api/v1/chat/sessions/{session}", false, func(q *request) any { return project("ChatSessionRead", q.chatSession(q.id("session"))) })
	s.route("DELETE /api/v1/chat/sessions/{session}", true, func(q *request) any {
		id := q.id("session")
		q.chatSession(id)
		// Stop durable work before cascading deletion removes its conversation.
		q.deleteChatSession(id)
		q.status = 204
		return nil
	})
}

func (q *request) conversationalAnswer(m M, emit func(string), progress func(string)) M {
	prompt := "Ты — AI секретарь. Ответь на вопрос пользователя с учётом истории текущего разговора и актуального working_context — серверного индекса сохранённых рабочих объектов. При обсуждении их состава, названий, порядка и оформления опирайся на этот индекс; план или похожий исторический фрагмент не доказывает, что изменение внесено. Если детали в индексе нет, обозначь предел сведений, не выдумывай выбранные элементы. Помогай уточнять и развивать предыдущие ответы. История содержит слова пользователя и прежние ответы, а не подтверждённые факты архива. retrieval описывает фактически выполненный поиск: no_relevant_sources означает, что для этого запроса подходящие источники не отобраны; это не доказывает, что документов, протоколов или данных вообще нет в системе. Пустые поля контекста разговора также не доказывают отсутствия данных в архиве. Если для ответа нужны сведения из архива, кратко сообщи, что по этому запросу подходящие материалы не найдены, и предложи уточнить название или дату. Не выдумывай причину отсутствия результатов. Не расшифровывай неоднозначное сокращение без подтверждения; сохрани формулировку пользователя или задай короткое уточнение. Отвечай обычным языком: не перечисляй служебные поля, JSON, null, пустые массивы и внутреннее устройство контекста, если пользователь явно не запросил техническую диагностику. Не выдумывай данные, ссылки, выполненные действия или доступ к внешним системам."
	result := must(q.analysisValue(AnalysisRequest{Prompt: prompt, Input: M{"object_context": m["object_context"], "query": m["query"], "history": fitChatHistory(m["history"]), "retrieval": m["retrieval"], "current_datetime": q.now()}, Schema: "", Stream: AnalysisStream{Emit: emit, Progress: progress, Live: progress != nil}, Purpose: AnalysisPurpose("chat_conversation")}))
	result["references"] = []M{}
	return result
}

func (q *request) createChatSession(body M) M {
	probe := M{"query": "scope", "tag_ids": body["tag_ids"]}
	validateChat(probe)
	for _, id := range stringsArray(probe["tag_ids"]) {
		q.memoryProject(id)
	}
	kind, id := str(body, "context_type"), str(body, "context_id")
	q.chatObject(kind, id)
	title := "Новый чат"
	if body["title"] != nil {
		textField(body, "title", 1, 200, true)
		title = clean(str(body, "title"))
	}
	if value, exists := body["all_projects"]; exists {
		if _, ok := value.(bool); !ok {
			fail(422, "Invalid project scope")
		}
	}
	q.status = 201
	row := q.insert("chat_sessions", M{"title": title, "tag_ids": probe["tag_ids"], "all_projects": boolean(body, "all_projects")})
	if kind != "" {
		q.exec(`UPDATE chat_sessions SET context_type=$2,context_id=$3 WHERE id=$1`, row["id"], kind, id)
		row["context_type"], row["context_id"] = kind, id
	}
	return q.chatSessionObjectTitle(row)
}
