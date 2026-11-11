package server

// These are conversation-local choices; they never change installed_skills.enabled.
func (q *request) chatSkillPreferences(original M) map[string]bool {
	result := map[string]bool{}
	if !validUUID(str(original, "session_id")) {
		return result
	}
	for _, row := range q.rows("SELECT skill_id,active FROM chat_skill_preferences WHERE session_id=$1 ORDER BY updated_at,skill_id", original["session_id"]) {
		result[str(row, "skill_id")] = boolean(row, "active")
	}
	return result
}

func (q *request) chatHasSelectedSkills(original M) bool {
	for _, active := range q.chatSkillPreferences(original) {
		if active {
			return true
		}
	}
	return false
}

func (q *request) chatApplySkillPreferences(original, agent M) {
	preferences := q.chatSkillPreferences(original)
	loaded := workflowRecords(agent["loaded"])
	revision := hash(preferences)
	defer func() {
		if agent["skill_preferences_revision"] == revision {
			agent["loaded"] = chatMergeTools(loaded, workflowRecords(agent["loaded"]), 24)
		}
		agent["skill_preferences_revision"] = revision
	}()
	kept := []M{}
	for _, pin := range workflowRecords(agent["skills"]) {
		if _, chosen := preferences[str(pin, "id")]; !chosen {
			kept = append(kept, pin)
		}
	}
	agent["skills"] = kept
	if !validUUID(str(original, "session_id")) {
		return
	}
	// SQL ordering makes the three-slot priority stable after a restart.
	for _, row := range q.rows(`SELECT s.id FROM chat_skill_preferences p JOIN installed_skills s ON s.id=p.skill_id
 WHERE p.session_id=$1 AND p.active AND s.enabled ORDER BY p.updated_at,p.skill_id`, original["session_id"]) {
		skill := q.skillRead(str(row, "id"))
		if boolean(obj(skill, "dependencies"), "available") {
			chatRememberSkill(agent, skill)
		}
	}
}

func (q *request) chatSessionSkills(session M) M {
	original := M{"session_id": session["id"], "tag_ids": session["tag_ids"], "all_projects": session["all_projects"]}
	if kind := str(session, "context_type"); kind != "" {
		original["object_context"] = q.chatScopedObjectPage(kind, str(session, "context_id"), original, 0, 30)
	}
	if rows := q.rows("SELECT id FROM chat_requests WHERE session_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1", session["id"]); len(rows) > 0 {
		original["id"] = rows[0]["id"]
	}
	agent := M{"skills": q.chatWorkingSkills(original)}
	// While a request is running, include methods explicitly read by its agent.
	rows := q.wfRows(`SELECT w.output#>'{context,tool_agent}' AS agent FROM wf_runs w
 JOIN chat_requests r ON w.object_type='chat' AND w.object_id=r.id::text
 WHERE r.session_id=$1 AND r.status NOT IN ('COMPLETED','FAILED') AND w.parent_id IS NULL
 AND w.output#>'{context,tool_agent}' IS NOT NULL ORDER BY r.created_at DESC,w.updated_at DESC LIMIT 1`, session["id"])
	if len(rows) > 0 {
		agent = obj(rows[0], "agent")
	}
	q.chatRestoreContinuation(original, agent)
	q.chatActivateContextSkills(original, agent)
	active := map[string]bool{}
	for _, skill := range q.chatActiveSkills(agent) {
		if skill["status"] == "active" {
			active[str(skill, "id")] = true
		}
	}
	preferences := q.chatSkillPreferences(original)
	items := []M{}
	for _, row := range q.rows("SELECT id,description,enabled,requirements FROM installed_skills ORDER BY id") {
		deps := q.skillDependencies(obj(row, "requirements"))
		ready := boolean(row, "enabled") && boolean(deps, "available")
		reason := ""
		if !boolean(row, "enabled") {
			reason = "Навык выключен в настройках приложения"
		} else if !boolean(deps, "available") {
			reason = "Недоступны обязательные инструменты навыка"
		}
		item := pick(row, "id", "description")
		item["available"], item["active"], item["reason"] = ready, ready && active[str(row, "id")], reason
		if choice, exists := preferences[str(row, "id")]; exists {
			item["selected"] = choice
		}
		items = append(items, item)
	}
	return M{"items": items, "active_limit": 3, "session_id": session["id"]}
}

func (s *Server) chatSkillRoutes() {
	s.route("GET /api/v1/chat/sessions/{session}/skills", false, func(q *request) any {
		return q.chatSessionSkills(q.chatSession(q.id("session")))
	})
	s.route("PUT /api/v1/chat/sessions/{session}/skills/{skill}", true, func(q *request) any {
		session := q.chatSession(q.id("session"))
		q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR UPDATE", session["id"])
		skill := q.skillRecord(q.r.PathValue("skill"), false)
		active, ok := q.body()["active"].(bool)
		if !ok {
			fail(422, "Укажите active")
		}
		if active {
			if num(q.one("SELECT count(*) AS n FROM chat_skill_preferences WHERE session_id=$1 AND active AND skill_id<>$2", session["id"], skill["id"]), "n") >= 3 {
				fail(422, "Одновременно можно выбрать до трёх навыков")
			}
			if !boolean(skill, "enabled") || !boolean(q.skillDependencies(obj(skill, "requirements")), "available") {
				fail(422, "Навык выключен или недоступны обязательные инструменты")
			}
			count, already := 0, false
			for _, item := range workflowRecords(q.chatSessionSkills(session)["items"]) {
				if boolean(item, "active") {
					count++
					already = already || item["id"] == skill["id"]
				}
			}
			if !already && count >= 3 {
				fail(422, "Одновременно активны до трёх навыков. Снимите галочку с одного из активных.")
			}
		}
		q.exec(`INSERT INTO chat_skill_preferences(session_id,skill_id,active) VALUES($1,$2,$3)
 ON CONFLICT(session_id,skill_id) DO UPDATE SET active=excluded.active,updated_at=now()`, session["id"], skill["id"], active)
		return q.chatSessionSkills(session)
	})
}
