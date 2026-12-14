package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	libreChatAgentID      = "agent_secretary"
	libreChatFirstMessage = "00000000-0000-0000-0000-000000000000"
	libreChatStreamRoute  = "/librechat/api/agents/chat/stream/{stream}"
)

func (s *Server) libreChatRoutes() {
	s.libreChatAssetsRoutes()
	const api = "/librechat/api"
	s.mux.HandleFunc("GET /librechat/health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("OK"))
	})
	user := M{"id": "secretary", "_id": "secretary", "name": "AI Секретарь", "role": "USER"}
	agent := M{"id": libreChatAgentID, "name": "AI Секретарь", "provider": "openAI", "model": "secretary", "tools": []any{}}
	settings := map[string]any{
		"/config": M{"appTitle": "AI Секретарь", "interface": M{"landingFooter": false, "modelSelect": false,
			"endpointsMenu": false, "temporaryChat": false, "presets": false}},
		"/user":                                user,
		"/roles/USER":                          M{"name": "USER", "permissions": M{"AGENTS": M{"USE": true}}},
		"/files/config":                        M{"endpoints": M{"agents": M{"disabled": true}}},
		"/endpoints":                           M{"agents": M{"userProvide": false, "order": 0, "capabilities": []any{}}},
		"/endpoints/token-config":              M{},
		"/projects":                            M{"projects": []any{}, "nextCursor": nil},
		"/user/settings/skills/active":         M{},
		"/files/speech/config/get":             M{"sttExternal": false, "ttsExternal": false},
		"/search/enable":                       false,
		"/keys":                                M{"expiresAt": nil},
		"/agents/" + libreChatAgentID:          agent,
		"/agents":                              M{"data": []M{agent}, "nextCursor": nil},
		"/agents/chat/queued-turns":            M{"queuedTurns": []any{}, "capability": M{"supported": false}, "revision": 0},
		"/agents/tools/web_search/auth":        M{"authenticated": false, "authTypes": []any{}},
		"/prompts/groups":                      M{"promptGroups": []any{}, "has_more": false},
		"/permissions/mcpServer/effective/all": M{},
		"/mcp/servers":                         M{},
		"/convos":                              M{"conversations": []any{}, "nextCursor": nil},
		"/banner":                              nil,
	}
	for _, path := range []string{"/files", "/user/settings/pinned-order", "/user/settings/favorites", "/user/settings/favorites/tools", "/presets", "/tags"} {
		settings[path] = []any{}
	}
	for path, value := range settings {
		s.mux.HandleFunc("GET "+api+path, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, value) })
	}
	s.mux.HandleFunc("GET "+api+"/agents/tools/calls", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, []any{})
	})
	s.mux.HandleFunc("GET "+api+"/share/link/{session}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, M{"success": false, "shareId": nil, "conversationId": r.PathValue("session")})
	})
	// The embedding uses the same server access as the Secretary application.
	// This token only signals a signed-in client to LibreChat's frontend.
	s.mux.HandleFunc("POST "+api+"/auth/refresh", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, M{"token": "secretary", "user": user})
	})
	s.route("GET "+api+"/convos/{session}", false, func(q *request) any {
		return libreChatConversation(q.chatSession(q.id("session")))
	})
	s.route("GET "+api+"/convos/{first}/{second}", false, func(q *request) any {
		if q.r.PathValue("first") == "gen_title" {
			return pick(q.chatSession(q.id("second")), "title")
		}
		if q.r.PathValue("second") == "subagents" {
			return M{"parentConversationId": q.id("first"), "children": []any{}, "childrenTruncated": false}
		}
		if q.r.PathValue("second") == "background-tasks" {
			return M{"conversationId": q.id("first"), "tasks": []any{}, "complete": true, "cancellable": false}
		}
		fail(404, "Not found")
		return nil
	})
	s.route("GET "+api+"/messages/{session}", true, func(q *request) any {
		id := q.id("session")
		q.chatSession(id)
		rows := q.rows(`SELECT r.*,r.session_id::text AS bound_session,r.created_at AS turn_started,
        (SELECT t.turn_id::text FROM librechat_turns t WHERE t.request_id=r.id ORDER BY t.created_at,t.turn_id LIMIT 1) AS client_message_id
FROM chat_requests r WHERE r.session_id=$1 ORDER BY r.created_at,r.id`, id)
		messages := []M{}
		parent := libreChatFirstMessage
		for _, row := range rows {
			request := str(row, "id")
			messageID := str(row, "client_message_id")
			if messageID == "" {
				messageID = request + "-user"
			}
			messages = append(messages, libreChatUserMessage(id, messageID, parent, str(row, "query")))
			parent = messageID
			for _, update := range workflowRecords(row["user_updates"]) {
				idPart := fmt.Sprintf("%s-user-%d", request, len(messages))
				messages = append(messages, libreChatUserMessage(id, idPart, parent, str(update, "text")))
				parent = idPart
			}
			status := q.libreChatStatus(row)
			if result := libreChatAnswer(status, ""); result != "" {
				messages = append(messages, libreChatAssistantMessage(id, request, parent, result))
				parent = request
			}
			q.libreChatViewed(row)
		}
		return messages
	})
	s.route("POST "+api+"/agents/chat/agents", true, func(q *request) any {
		body := q.body()
		textField(body, "text", 1, 200000, true)
		turn := str(body, "messageId")
		if !validUUID(turn) {
			fail(422, "Invalid message ID")
		}
		session := str(body, "conversationId")
		if session == "" || session == "new" {
			// A retry before the client receives the new session still uses the same message ID.
			q.exec("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "librechat-turn:"+turn)
			if rows := q.rows(`SELECT c.session_id::text AS id, t.created_at, t.request_id::text AS request_id FROM librechat_turns t JOIN librechat_conversations c USING (owner_id,conversation_id) WHERE t.turn_id=$1`, turn); len(rows) != 0 {
				return libreChatGeneration(str(rows[0], "id"), str(rows[0], "request_id"), rows[0]["created_at"])
			}
			session = str(q.createChatSession(M{"all_projects": true}), "id")
		}
		if !validUUID(session) {
			fail(422, "Invalid conversation ID")
		}
		q.chatSession(session)
		q.exec("SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", "librechat-session:"+session)
		q.exec(`INSERT INTO librechat_conversations(owner_id,conversation_id,session_id) VALUES('secretary',$1,$1) ON CONFLICT(session_id) DO NOTHING`, session)
		binding := q.one(`SELECT owner_id,conversation_id FROM librechat_conversations WHERE session_id=$1`, session)
		if rows := q.rows(`SELECT created_at, request_id::text FROM librechat_turns WHERE owner_id=$1 AND conversation_id=$2 AND turn_id=$3`, binding["owner_id"], binding["conversation_id"], turn); len(rows) != 0 {
			return libreChatGeneration(session, str(rows[0], "request_id"), rows[0]["created_at"])
		}
		request := q.enqueueChatRequest(M{"query": body["text"], "session_id": session, "history": []any{}})
		q.exec(`INSERT INTO librechat_turns(owner_id,conversation_id,turn_id,request_id) VALUES($1,$2,$3,$4)`, binding["owner_id"], binding["conversation_id"], turn, request["id"])
		row := q.one(`SELECT created_at FROM librechat_turns WHERE owner_id=$1 AND conversation_id=$2 AND turn_id=$3`, binding["owner_id"], binding["conversation_id"], turn)
		q.status = http.StatusOK
		return libreChatGeneration(session, str(request, "id"), row["created_at"])
	})
	s.route("GET "+api+"/agents/chat/active", false, func(q *request) any {
		return M{"activeJobIds": []any{}}
	})
	s.route("GET "+api+"/agents/chat/status/{session}", false, func(q *request) any {
		id := q.id("session")
		row := q.libreChatLatest(id)
		if row == nil || libreChatTerminal(q.chatWorkState(row)) {
			return M{"active": false}
		}
		result := libreChatGeneration(id, str(row, "id"), row["turn_started"])
		result["active"] = true
		result["status"] = "running"
		result["createdAt"] = result["generationCreatedAt"]
		result["aggregatedContent"] = []any{}
		return result
	})
	s.route("POST "+api+"/agents/chat/abort", true, func(q *request) any {
		body := q.body()
		id := str(body, "streamId")
		if id == "" {
			id = str(body, "conversationId")
		}
		if !validUUID(id) {
			fail(422, "Invalid conversation ID")
		}
		row := q.libreChatLatest(id)
		if row != nil && num(body, "generationCreatedAt") == float64(libreChatMillis(row["turn_started"])) && !libreChatTerminal(q.chatWorkState(row)) {
			q.cancelChatRequest(str(row, "id"))
		}
		return M{"success": true, "final": true, "aborted": true, "conversationId": id}
	})
	s.mux.HandleFunc("GET "+libreChatStreamRoute, s.libreChatStream)
}

func (q *request) libreChatLatest(session string) M {
	rows := q.rows(`SELECT r.*, r.session_id::text AS bound_session, t.turn_id::text, t.created_at AS turn_started,
       COALESCE(l.partial_answer,'') AS partial_answer
FROM librechat_conversations c JOIN librechat_turns t USING (owner_id,conversation_id)
JOIN chat_sessions s ON s.id=c.session_id AND s.context_type<>'mcp'
JOIN chat_requests r ON r.id=t.request_id LEFT JOIN chat_request_live l ON l.request_id=r.id
WHERE c.session_id=$1 ORDER BY t.created_at DESC,t.turn_id DESC LIMIT 1`, session)
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func libreChatMillis(value any) int64 {
	if dt, ok := value.(time.Time); ok {
		return dt.UnixMilli()
	}
	parsed, _ := time.Parse(time.RFC3339Nano, fmt.Sprint(value))
	return parsed.UnixMilli()
}

func libreChatGeneration(session, requestID string, started any) M {
	return M{"streamId": session, "conversationId": session, "generationCreatedAt": libreChatMillis(started),
		"responseMessageId": requestID, "status": "started", "generationProtocolVersion": 1}
}

func libreChatConversation(row M) M {
	id := str(row, "id")
	return M{"_id": id, "conversationId": id, "title": row["title"], "endpoint": "agents", "agent_id": libreChatAgentID,
		"user": "secretary", "createdAt": row["created_at"], "updatedAt": row["updated_at"], "messages": []any{}, "tags": []any{}, "files": []any{}}
}

func libreChatUserMessage(session, id, parent, text string) M {
	return M{"messageId": id, "parentMessageId": parent, "conversationId": session, "sender": "User", "text": text, "isCreatedByUser": true, "endpoint": "agents"}
}

func libreChatAssistantMessage(session, id, parent, answer string) M {
	return M{"messageId": id, "parentMessageId": parent, "conversationId": session, "sender": "AI Секретарь", "model": libreChatAgentID,
		"text": "", "content": []M{{"type": "text", "text": answer}}, "isCreatedByUser": false, "endpoint": "agents", "attachments": []any{}}
}

func libreChatTerminal(state string) bool {
	switch state {
	case "complete", "failed", "cancelled", "paused", "waiting_user":
		return true
	}
	return false
}

func (q *request) libreChatViewed(row M) {
	if row["status"] == "COMPLETED" || row["status"] == "FAILED" {
		q.exec(`UPDATE chat_requests SET read_revision=$2 WHERE id=$1 AND result_revision=$2 AND read_revision<$2`, row["id"], row["result_revision"])
	}
}

func libreChatAnswer(status M, draft string) string {
	dialogue := strings.Join(stringsArray(status["messages"]), "\n\n")
	answer := str(status, "answer")
	if answer == "" {
		draft = strings.TrimSpace(draft)
		switch {
		case draft == "":
			answer = str(status, "error")
		case !strings.HasPrefix(dialogue, draft) && !strings.HasSuffix(dialogue, "\n\n"+draft):
			answer = draft
		}
	}
	parts := []string{}
	for _, page := range workflowRecords(status["pages"]) {
		parts = append(parts, "!"+libreChatLink(str(page, "title"), str(page, "url")))
	}
	if dialogue != "" {
		parts = append(parts, dialogue)
	}
	if answer != "" && dialogue != answer && !strings.HasSuffix(dialogue, "\n\n"+answer) {
		parts = append(parts, answer)
	}
	for _, file := range workflowRecords(status["files"]) {
		if !strings.Contains(answer, str(file, "path")) {
			parts = append(parts, libreChatLink(str(file, "name"), str(file, "path")))
		}
	}
	return strings.Join(parts, "\n\n")
}

var libreChatLinkLabel = strings.NewReplacer("[", " ", "]", " ", "<", " ", ">", " ", "\n", " ", "\r", " ")

func libreChatLink(name, href string) string {
	return "[" + libreChatLinkLabel.Replace(name) + "](<" + href + ">)"
}

func (s *Server) libreChatStream(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("stream")
	if !validUUID(id) {
		writeJSON(w, 422, M{"detail": "Invalid conversation ID"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, 500, M{"detail": "Streaming unavailable"})
		return
	}
	ctx := r.Context()
	var emitted bool
	var turn, published string
	var userMessage M
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	send := func(data M) {
		body, err := json.Marshal(data)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", body)
		flusher.Flush()
	}
	for {
		var status, row, session M
		_, err := s.job(ctx, func(q *request) bool {
			row = q.libreChatLatest(id)
			if row == nil {
				return false
			}
			session = q.chatSession(id)
			status = q.libreChatStatus(row)
			if libreChatTerminal(str(status, "state")) {
				q.libreChatViewed(row)
			}
			if !emitted {
				text := str(row, "query")
				for _, message := range q.chatPublicDialogue(row["id"]) {
					if message["role"] == "user" {
						text = str(message, "content")
					}
				}
				parent := libreChatFirstMessage
				previous := q.rows(`SELECT id::text FROM chat_requests WHERE session_id=$1 AND (created_at,id)<($2::timestamptz,$3::uuid)
AND (answer<>'' OR error IS NOT NULL) ORDER BY created_at DESC,id DESC LIMIT 1`, id, row["created_at"], row["id"])
				if len(previous) > 0 {
					parent = str(previous[0], "id")
				}
				userMessage = libreChatUserMessage(id, str(row, "turn_id"), parent, text)
			}
			return true
		})
		if err != nil || row == nil || emitted && turn != str(row, "turn_id") {
			if !emitted {
				writeJSON(w, 404, M{"detail": "Conversation generation unavailable"})
			}
			return
		}
		if !emitted {
			turn = str(row, "turn_id")
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("X-Accel-Buffering", "no")
			emitted = true
			send(M{"created": true, "message": userMessage, "streamId": id})
		}
		if libreChatTerminal(str(status, "state")) {
			send(M{"final": true, "conversation": libreChatConversation(session), "title": session["title"], "requestMessage": userMessage,
				"responseMessage": libreChatAssistantMessage(id, str(row, "id"), turn, libreChatAnswer(status, "")), "generationProtocolVersion": 1})
			return
		}
		// Synchronize the visible message because the draft can be cleared
		// or rewritten between attempts.
		text := libreChatAnswer(status, str(row, "partial_answer"))
		if text != published {
			send(M{"sync": true, "resumeState": M{
				"conversationId": id, "userMessage": userMessage, "responseMessageId": row["id"],
				"aggregatedContent": []M{{"type": "text", "text": text}},
			}})
			published = text
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
