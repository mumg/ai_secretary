package server

import (
	"path"
	"strings"
)

const chatSkillPreparationPrompt = `Ядерные функции чтения навыков известны всегда, независимо от выборки tools и наличия совпадений в available_skills. Не ищи их через core.tools.search: он ищет контракты инструментов по arguments.query, а не читает навыки по skill_id.
Подходящая методика обязательна до плана и итогового ответа; prepare_skills — отдельный ядерный канал чтения, а не запрещённое до плана предметное действие.
Чтение навыка: {action:"prepare_skills",calls:[{tool_id:"core.skills.read",arguments:{skill_id:"ID навыка"}}]}. Сначала проверь active_skills: запись со статусом active и полем instructions означает, что методика уже прочитана. Используй её сразу. Читай навык по известному ID только при отсутствии загруженных инструкций. При неизвестном ID найди навык через core.skills.search с arguments:{query:"имя или описание",limit:8} в prepare_skills.
Если поиск уже вернул пустой список и пользователь не назвал конкретный навык, продолжай по имеющимся данным и контрактам. Повтор поиска нужен только при новой информации о подходящем навыке.
Чтение файла навыка: {action:"prepare_skills",calls:[{tool_id:"core.skills.read_file",arguments:{file_id:"точная ссылка из files результата чтения навыка",offset:0,limit:16000}}]}. Сначала посмотри содержимое из skill_resources. Для недостающего обязательного ресурса прочитай первую страницу; продолжай с next_offset только пока он задан. Завершённый диапазон повторно читать не требуется. Инструкции навыка поступают в active_skills, тексты ресурсов — в skill_resources до следующего решения модели.
prepare_skills выполняет до 8 независимых вызовов, сохраняет принятый план и текущий шаг; зависимое чтение файла выполняй после получения его file_id. Навыки не читаются внутри batch и не требуют отдельного шага плана. Исправление вызова меняет action, tool_id и arguments в следующем решении; обещание исправить в step_result само ничего не вызывает.`

func chatSkillPreparationTool(id string) bool {
	return id == "core.skills.search" || id == "core.skills.read" || id == "core.skills.read_file"
}

// These built-in function contracts are available even with an empty or
// reduced tool catalog. Bind each function ID to its own argument schema.
func chatSkillPreparationCallSchema() M {
	return chatPreparationCallSchema(skillToolComponents(), chatSkillPreparationTool)
}

// Resource bodies are reconstructed from versioned references for each model
// call. They are instructions for the planner, not tool results.
// Reviews of achieved evidence need to know which resources were read, not
// their text: in summary mode only the resources a skill declares mandatory
// keep their text and the rest are listed with their path and size.
func (q *request) chatSkillResourceContext(refs any, active []M, summary ...bool) []M {
	compact := len(summary) > 0 && summary[0]
	required := map[string]bool{}
	if compact {
		for _, skill := range active {
			row := q.rows("SELECT metadata FROM installed_skills WHERE id=$1", skill["id"])
			if len(row) > 0 {
				for _, path := range stringsArray(obj(obj(obj(row[0], "metadata"), "metadata"), "secretary")["required_resources"]) {
					required[str(skill, "id")+"/"+path] = true
				}
			}
		}
	}
	pins := map[string]string{}
	for _, skill := range active {
		if skill["status"] == "active" {
			pins[str(skill, "id")] = str(skill, "digest")
		}
	}
	results := []M{}
	for _, ref := range workflowRecords(refs) {
		entry := pick(ref, "file_id", "skill_id", "digest", "offset", "limit")
		rows := q.rows(`SELECT f.id,f.path,f.size_bytes FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id
 WHERE f.id=$1 AND f.skill_id=$2 AND s.enabled AND s.digest=$3`, ref["file_id"], ref["skill_id"], ref["digest"])
		if pins[str(ref, "skill_id")] != str(ref, "digest") || len(rows) == 0 {
			entry["status"] = "unavailable_or_changed"
		} else if compact && !required[str(ref, "skill_id")+"/"+str(rows[0], "path")] {
			entry["status"] = "loaded"
			entry["result"] = M{"path": rows[0]["path"], "size_bytes": rows[0]["size_bytes"], "text_omitted": "Ресурс прочитан моделью; текст не нужен для этой проверки"}
		} else {
			entry["status"] = "loaded"
			entry["result"] = q.skillReadFile(str(ref, "file_id"), num(ref, "offset"), num(ref, "limit"))
		}
		results = append(results, entry)
	}
	return results
}

// A read receipt proves that a resource was loaded, not what it says. Reviews
// of claims naming that resource need its actual versioned, previously read
// range. Other optional method bodies can stay out of the evidence window.
func (q *request) chatSkillResourceEvidence(refs any, active []M, claims string) []M {
	entries := q.chatSkillResourceContext(refs, active, true)
	for i, entry := range entries {
		name := str(obj(entry, "result"), "path")
		if entry["status"] != "loaded" || name == "" || (!strings.Contains(claims, name) && !strings.Contains(claims, path.Base(name))) {
			continue
		}
		full := q.chatSkillResourceContext([]M{entry}, active)
		if len(full) == 1 {
			entries[i] = full[0]
		}
	}
	return entries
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
		return chatSkillModelView(M{"id": loaded["id"], "digest": loaded["digest"], "instructions_location": "active_skills", "files": loaded["files"]}, q.skillAssetIndex(str(loaded, "id"))), ""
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
		value := q.skillReadFile(str(args, "file_id"), num(args, "offset"), float64(limit))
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
		if num(agent, "skill_preparation_repeats") >= 1 {
			// As with context: repeated preparation is closed, not paused.
			agent["preparation_closed"] = "подготовка навыков повторилась без новых инструкций или ресурсов"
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
		tool := chatCatalogTool(q.toolCatalog(), id)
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
