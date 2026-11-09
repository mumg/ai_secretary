package server

func chatSkillPreparationTool(id string) bool {
	return id == "core.skills.search" || id == "core.skills.read" || id == "core.skills.read_file"
}

func chatProgramSkillProblem(id string) string {
	if chatPlannerContextRead(id) && id != "core.chat_context.read" {
		return chatContextReadInstruction()
	}
	if chatSkillPreparationTool(id) {
		return "Чтение и поиск навыков внутри программы запрещены. Используй action=prepare_skills вне скрипта: получи инструкции и нужные ресурсы в контекст планировщика, затем составь программу. Инструмент: " + id
	}
	return ""
}

// Resource bodies are reconstructed from versioned references for each model
// call. They are instructions for the planner, not opaque program artifacts.
func (q *request) chatSkillResourceContext(refs any, active []M) []M {
	pins := map[string]string{}
	for _, skill := range active {
		if skill["status"] == "active" {
			pins[str(skill, "id")] = str(skill, "digest")
		}
	}
	results := []M{}
	for _, ref := range workflowRecords(refs) {
		entry := pick(ref, "file_id", "skill_id", "digest", "offset", "limit")
		rows := q.rows(`SELECT f.id FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id
 WHERE f.id=$1 AND f.skill_id=$2 AND s.enabled AND s.digest=$3`, ref["file_id"], ref["skill_id"], ref["digest"])
		if pins[str(ref, "skill_id")] != str(ref, "digest") || len(rows) == 0 {
			entry["status"] = "unavailable_or_changed"
		} else {
			entry["status"] = "loaded"
			entry["result"] = q.skillReadFile(str(ref, "file_id"), int(num(ref, "offset")), int(num(ref, "limit")))
		}
		results = append(results, entry)
	}
	return results
}

func (q *request) chatPrepareSkillCall(call, agent, original M) (result M, problem string) {
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(apiError); ok && e.Status < 500 {
				result, problem = nil, e.Detail
			} else {
				panic(p)
			}
		}
	}()
	id, args := str(call, "tool_id"), obj(call, "arguments")
	preferences := q.chatSkillPreferences(original)
	switch id {
	case "core.skills.search":
		items := []M{}
		for _, skill := range q.skillSearch(str(args, "query"), int(num(args, "limit"))) {
			if chosen, exists := preferences[str(skill, "id")]; !exists || chosen {
				items = append(items, skill)
			}
		}
		return M{"items": items}, ""
	case "core.skills.read":
		if chosen, exists := preferences[str(args, "skill_id")]; exists && !chosen {
			return nil, "Навык отключён пользователем для этого чата"
		}
		loaded := q.skillRead(str(args, "skill_id"))
		if !boolean(obj(loaded, "dependencies"), "available") {
			return nil, "Недоступны обязательные инструменты навыка"
		}
		chatRememberSkill(agent, loaded)
		return M{"id": loaded["id"], "digest": loaded["digest"], "instructions_location": "active_skills", "files": loaded["files"]}, ""
	case "core.skills.read_file":
		file := q.one(`SELECT f.skill_id,s.digest FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE f.id=$1 AND s.enabled`, args["file_id"])
		active := q.chatActiveSkills(agent)
		loaded := false
		for _, skill := range active {
			loaded = loaded || skill["id"] == file["skill_id"] && skill["digest"] == file["digest"] && skill["status"] == "active"
		}
		if !loaded {
			return nil, "Сначала загрузи текущую версию навыка через prepare_skills/core.skills.read"
		}
		if chosen, exists := preferences[str(file, "skill_id")]; exists && !chosen {
			return nil, "Навык отключён пользователем для этого чата"
		}
		limit := int(num(args, "limit"))
		if limit == 0 {
			limit = 16000
		}
		value := q.skillReadFile(str(args, "file_id"), int(num(args, "offset")), limit)
		ref := M{"file_id": args["file_id"], "skill_id": file["skill_id"], "digest": file["digest"], "offset": value["offset"], "limit": limit}
		if ref["offset"] == nil {
			ref["offset"] = 0
		}
		refs := []M{ref}
		for _, old := range workflowRecords(agent["skill_resource_refs"]) {
			current := false
			for _, skill := range active {
				current = current || skill["id"] == old["skill_id"] && skill["digest"] == old["digest"] && skill["status"] == "active"
			}
			if !current {
				continue
			}
			if old["file_id"] != ref["file_id"] || num(old, "offset") != num(ref, "offset") {
				refs = append(refs, old)
			}
		}
		if len(refs) > 64 || len(workflowJSON(q.chatSkillResourceContext(refs, active))) > 192<<10 {
			return nil, "Ресурсы методики превышают бюджет подготовки (64 порции, 192 КиБ); выбери только необходимые для текущего этапа"
		}
		agent["skill_resource_refs"] = refs
		return pick(value, "id", "skill_id", "path", "offset", "next_offset", "total", "text_available"), ""
	}
	return nil, "Подготовка разрешает только поиск и чтение навыков"
}

// A separate, read-only planner channel. Never dispatch arbitrary tools here,
// create child workflows, change the task understanding, or clear its ledger.
func (q *request) chatPrepareSkills(decision, agent, original M) {
	agent["turn"] = num(agent, "turn") + 1
	agent["last_action"] = "prepare_skills"
	defer func() {
		// Include invalid requests: repeated validation errors are no progress.
		fingerprint := hash(M{"results": agent["skill_preparation"], "resources": agent["skill_resource_refs"], "skills": agent["skills"]})
		if fingerprint == agent["skill_preparation_fingerprint"] {
			agent["skill_preparation_repeats"] = num(agent, "skill_preparation_repeats") + 1
		} else {
			agent["skill_preparation_repeats"] = 0
		}
		agent["skill_preparation_fingerprint"] = fingerprint
		if num(agent, "skill_preparation_repeats") >= 2 {
			q.chatProgramPause(agent, original, "Подготовка навыков повторяется без новых инструкций или ресурсов")
		}
	}()
	calls := workflowRecords(decision["calls"])
	results := []M{}
	agent["skill_preparation"] = results
	if len(calls) == 0 || len(calls) > 8 {
		agent["skill_preparation"] = []M{{"error": "Подготовка содержит от 1 до 8 вызовов"}}
		return
	}
	for _, call := range calls {
		id := str(call, "tool_id")
		tool := chatProgramTool(q.toolCatalog(), id)
		if !chatSkillPreparationTool(id) || tool == nil {
			agent["skill_preparation"] = []M{{"error": "Подготовка разрешает только core.skills.search, core.skills.read, core.skills.read_file"}}
			return
		}
		if problem := workflowSchemaProblem(obj(tool, "input_schema"), obj(call, "arguments")); problem != "" {
			agent["skill_preparation"] = []M{{"tool_id": id, "error": problem}}
			return
		}
	}
	for _, call := range calls {
		value, problem := q.chatPrepareSkillCall(call, agent, original)
		result := M{"tool_id": call["tool_id"], "arguments": call["arguments"], "result": value}
		if problem != "" {
			result["error"] = problem
		}
		results = append(results, result)
		q.chatActivity(original["id"], newID(), "skill_preparation", "Подготовка навыка для планировщика", result)
	}
	agent["skill_preparation"] = results
}
