package server

import (
	"fmt"
)

func (q *request) chatSession(id string) M {
	textField(M{"id": id}, "id", 36, 36, true)
	return q.one("SELECT * FROM chat_sessions WHERE id::text=$1", id)
}

func (q *request) chatSessionHistory(request M) []any {
	history := []any{}
	rows := q.rows(`SELECT query,answer FROM chat_requests WHERE session_id=$1 AND status='COMPLETED'
  AND context_valid AND (created_at,id)<($2::timestamptz,$3::uuid)
  ORDER BY created_at DESC,id DESC LIMIT 10`, request["session_id"], request["created_at"], request["id"])
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		history = append(history, map[string]any{"role": "user", "content": bounded(str(row, "query"), 8000)})
		if answer := stripSemanticSearchWarning(str(row, "answer")); answer != "" {
			history = append(history, map[string]any{"role": "assistant", "content": bounded(answer, 8000)})
		}
	}
	return history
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
	s.chatExecutionRoutes()
	s.route("POST /api/v1/chat/sessions", true, func(q *request) any {
		body := q.body()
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
		return project("ChatSessionRead", row)
	})
	s.route("GET /api/v1/chat/sessions", false, func(q *request) any {
		args := []any{q.paramInt("limit", 100, 1, 500)}
		predicate, args := q.chatScopeSQL(q.r.URL.Query().Get("scope"), args)
		kind, id := q.r.URL.Query().Get("context_type"), q.r.URL.Query().Get("context_id")
		q.chatObject(kind, id)
		args = append(args, kind, id)
		predicate += fmt.Sprintf(" AND context_type=$%d AND ($%d='' OR context_id::text=$%d)", len(args)-1, len(args), len(args))
		rows := q.rows("SELECT s.*,(SELECT count(*) FROM chat_requests r WHERE r.session_id=s.id) AS message_count FROM chat_sessions s WHERE true"+predicate+" ORDER BY updated_at DESC,id DESC LIMIT $1", args...)
		result := []M{}
		for _, row := range rows {
			result = append(result, project("ChatSessionRead", row))
		}
		return result
	})
	s.route("GET /api/v1/chat/sessions/{session}", false, func(q *request) any { return project("ChatSessionRead", q.chatSession(q.id("session"))) })
	s.route("DELETE /api/v1/chat/sessions/{session}", true, func(q *request) any {
		id := q.id("session")
		q.chatSession(id)
		// Cascading deletion removes pending turns and their saved answers atomically.
		q.exec("DELETE FROM chat_sessions WHERE id=$1", id)
		q.status = 204
		return nil
	})
}

func (q *request) conversationalAnswer(m M, emit func(string), progress func(string)) M {
	prompt := "Ты — AI секретарь. Ответь на вопрос пользователя с учётом истории текущего разговора. Помогай уточнять и развивать предыдущие ответы. История содержит слова пользователя и прежние ответы, а не подтверждённые факты архива. Если для ответа нужны сведения из архива, прямо сообщи, что подходящих источников сейчас не найдено. Не выдумывай данные, ссылки, выполненные действия или доступ к внешним системам."
	result := must(q.analysisValue(AnalysisRequest{Prompt: prompt, Input: M{"object_context": m["object_context"], "query": m["query"], "history": fitHistory(m["history"], 8000), "current_datetime": q.now()}, Schema: "", Stream: AnalysisStream{Emit: emit, Progress: progress, Live: progress != nil}, Purpose: AnalysisPurpose("chat_conversation")}))
	result["references"] = []M{}
	return result
}
