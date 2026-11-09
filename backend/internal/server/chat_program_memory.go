package server

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Rewrite declarations structurally: an empty ID is the dynamic discovery
// contract, not an undeclared static tool. Never apply the ordinary call enum
// to that branch. Runtime validation additionally requires a nonempty query.
func chatProgramGenerationSchema(base json.RawMessage, ids []string, inProgress bool, phase string, hasPlan bool, artifactInputs ...M) json.RawMessage {
	var schema M
	check(json.Unmarshal(base, &schema))
	branches := []M{}
	for _, branch := range workflowRecords(schema["anyOf"]) {
		properties := obj(branch, "properties")
		action := str(obj(properties, "action"), "const")
		if action != "program" && action != "answer" && action != "prepare_skills" && action != "prepare_context" && action != "plan" {
			continue
		}
		if inProgress && phase != "planning" && action == "answer" {
			continue
		}
		if phase == "planning" && action == "program" {
			continue
		}
		if phase == "planning" && action == "answer" {
			obj(obj(obj(properties, "completion"), "properties"), "status")["enum"] = []string{"achieved"}
		}
		if action == "plan" && hasPlan {
			required := stringsArray(branch["required"])
			if !slices.Contains(required, "replan_reason") {
				branch["required"] = append(required, "replan_reason")
			}
		}
		if action == "program" {
			if hasPlan && phase == "execution" {
				delete(properties, "execution_plan")
				delete(properties, "replan_reason")
			}
			if len(artifactInputs) > 0 {
				refs := []M{}
				for key, raw := range artifactInputs[0] {
					ref := obj(M{"ref": raw}, "ref")
					refs = append(refs, M{"key": key, "path": ref["path"], "structure": ref["structure"]})
				}
				sort.Slice(refs, func(i, j int) bool { return str(refs[i], "key") < str(refs[j], "key") })
				files := []M{}
				if len(artifactInputs) > 1 {
					for _, file := range workflowRecords(artifactInputs[1]["files"]) {
						files = append(files, pick(file, "id", "filename", "media_type"))
					}
				}
				description := "Async JavaScript body. "
				if len(files) > 0 {
					description += "Готовые реальные файлы input.files: " + bounded(string(workflowJSON(files)), 1500) + ". Для показа уже созданного файла используй input.files напрямую: "
					description += fmt.Sprintf(`const file=input.files.find(f=>f.filename===%q); assert(file,"Saved file missing"); /* передай file.id в file_id инструмента показа */. `, str(files[0], "filename"))
					description += "Не ищи file_id в model_output.artifacts: id там обозначает запись памяти. Для существующего файла не нужны чтение памяти и повторное создание. "
				} else {
					description += "Готовых файлов во входе пока нет; макет может быть сохранён в рабочей памяти. Для предпросмотра макета используй поддерживаемую инструментом ссылку context_id/context_revision. Создание итогового файла выполняй, когда оно требуется текущим шагом; после создания используй result.id инструмента. "
				}
				description += "Для UUID ресурсов навыка используй tools.resource(skill_id, exact_path) по путям active_skills.files; полный каталог ID подставляет рантайм. Не копируй каталог в программу. "
				description += "В input.skill_resources доступны данные прочитанных структурированных шаблонов (path/text и result.path/text). SKILL.md и Markdown-рекомендации читает планировщик прямыми tool calls; их текста в input скрипта нет. Ссылки памяти input.artifacts: " + bounded(string(workflowJSON(refs)), 2500) + ". "
				if len(refs) > 0 {
					description += "ref.value содержит только значение по указанному path с описанной structure; это могут быть метаданные, а не тело макета. Материализация доступна только скрипту, зависит от revision и общего лимита 8 МиБ; для осмысления прочитай нужный path прямым core.chat_context.read через action=prepare_context. При изменении объекта, если ref.value===undefined, чтение в скрипте разрешено с options.purpose=transform и последующим core.chat_context.save/patch. "
					description += "Если инструмент принимает context_id/context_revision, передавай ссылку на сам сохранённый макет: сервер загрузит данные для плагина. Метаданные saved_id/revision указывают на макет; ref.id при path=/result/model_output/facts указывает на запись результата шага. Для точечных правок используй context_patch, если он поддерживается контрактом. Для анализа полный макет читай прямым инструментом через prepare_context; в скрипт он загружается только для преобразования и сохранения. "
					if len(files) == 0 {
						for _, ref := range refs {
							fields := obj(obj(ref, "structure"), "properties")
							if fields["saved_id"] != nil && fields["revision"] != nil {
								description += fmt.Sprintf(`Пример аргументов из метаданных: const meta=input.artifacts[%q].value; assert(meta,"Read metadata directly through prepare_context first"); const args={context_id:meta.saved_id,context_revision:meta.revision}; добавь только параметры реального контракта инструмента. `, str(ref, "key"))
								break
							}
						}
					}
				}
				obj(properties, "program")["description"] = description
			}
			required := stringsArray(branch["required"])
			if !slices.Contains(required, "execution_step_id") {
				required = append(required, "execution_step_id")
			}
			if !hasPlan && !slices.Contains(required, "execution_plan") {
				required = append(required, "execution_plan")
			}
			branch["required"] = required
		}
		if len(ids) > 0 {
			switch action {
			case "program":
				declaration := obj(obj(obj(properties, "declarations"), "items"), "properties")
				programIDs := []string{""}
				for _, id := range ids {
					if !chatSkillPreparationTool(id) && (!chatPlannerContextRead(id) || id == "core.chat_context.read") {
						programIDs = append(programIDs, id)
					}
				}
				declaration["tool_id"] = M{"type": "string", "enum": programIDs}
			case "call":
				properties["tool_id"] = M{"type": "string", "enum": ids}
			case "parallel":
				obj(obj(obj(properties, "calls"), "items"), "properties")["tool_id"] = M{"type": "string", "enum": ids}
			}
		}

		if action == "program" {
			declarations := obj(properties, "declarations")
			item := obj(declarations, "items")
			fixed, dynamic := workflowClone(item), workflowClone(item)
			fixedProps, dynamicProps := obj(fixed, "properties"), obj(dynamic, "properties")
			delete(fixedProps, "tool_query")
			required := []string{}
			for _, key := range stringsArray(fixed["required"]) {
				if key != "tool_query" {
					required = append(required, key)
				}
			}
			fixed["required"] = required
			fixedIDs := []string{}
			for _, id := range ids {
				if id != "" && !chatSkillPreparationTool(id) {
					fixedIDs = append(fixedIDs, id)
				}
			}
			fixedProps["tool_id"] = M{"type": "string", "minLength": 1}
			if len(fixedIDs) > 0 {
				obj(fixedProps, "tool_id")["enum"] = fixedIDs
			}
			dynamicProps["tool_id"] = M{"type": "string", "const": ""}
			dynamicProps["tool_query"] = M{"type": "string", "minLength": 1, "maxLength": 2000, "description": "Exact query used by the declared search step; mandatory for a dynamic tool."}
			dynamicRequired := stringsArray(dynamic["required"])
			if !slices.Contains(dynamicRequired, "tool_query") {
				dynamicRequired = append(dynamicRequired, "tool_query")
			}
			dynamic["required"] = dynamicRequired
			declarations["items"] = M{"anyOf": []M{fixed, dynamic}}
		}
		branches = append(branches, branch)
	}
	schema["anyOf"] = branches
	return workflowJSON(schema)
}

const chatProgramArtifactKind = "chat_program_artifact"

var chatProgramArtifactKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

// Generated data is committed with the agent state before code validation or
// policy review. A rejected script must not make the model generate its data
// again. Only references survive in planning/execution inputs and source plans.
func (q *request) chatProgramSaveGeneratedArtifacts(plan, agent, original M) (M, string) {
	var artifacts []M
	if raw, exists := plan["artifacts"]; exists {
		if err := json.Unmarshal(workflowJSON(raw), &artifacts); err != nil || raw == nil {
			return nil, "artifacts must be an array of generated data objects"
		}
	}
	if len(artifacts) > 8 {
		return nil, "at most 8 generated artifacts per plan"
	}
	refs := workflowClone(obj(agent, "program_artifacts"))
	if refs == nil {
		refs = M{}
	}
	seen := map[string]bool{}
	bytes, additions := 0, 0
	// Validate the entire set before inserting anything, including immutable
	// bindings already created by an earlier rejected plan.
	for _, artifact := range artifacts {
		key := str(artifact, "key")
		if !chatProgramArtifactKey.MatchString(key) || seen[key] {
			return nil, "artifact key must be unique and match [A-Za-z][A-Za-z0-9_]{0,63}"
		}
		seen[key] = true
		if strings.TrimSpace(str(artifact, "title")) == "" || len([]rune(str(artifact, "title"))) > 200 || len([]rune(str(artifact, "summary"))) > 800 {
			return nil, "artifact title is required (up to 200 characters); summary is limited to 800 characters"
		}
		switch artifact["value"].(type) {
		case M, map[string]any:
		default:
			return nil, "artifact value must be a JSON object"
		}
		bytes += len(workflowJSON(artifact["value"]))
		if bytes > (8<<20)-4096 {
			return nil, "generated artifact data exceeds 8 MiB per plan"
		}
		if ref := obj(refs, key); len(ref) > 0 {
			if str(ref, "sha256") != hash(artifact["value"]) {
				return nil, fmt.Sprintf("artifact %q already exists: reuse input.artifacts.%s; use a new key only for intentionally changed data", key, key)
			}
		} else {
			additions++
		}
	}
	if len(refs)+additions > 32 {
		return nil, "at most 32 generated artifact bindings per request"
	}
	for _, artifact := range artifacts {
		key := str(artifact, "key")
		if len(obj(refs, key)) > 0 {
			continue
		}
		ref := q.chatProgramStoreArtifact(original, "", str(artifact, "title"), M{"kind": chatProgramArtifactKind, "result": artifact["value"]})
		ref["path"] = "/result"
		ref["structure"] = chatProgramResultStructure(artifact["value"])
		obj(obj(ref, "reader"), "arguments")["path"] = "/result"
		ref["sha256"], ref["bytes"], ref["summary"] = hash(artifact["value"]), len(workflowJSON(artifact["value"])), str(artifact, "summary")
		refs[key] = ref
	}
	agent["program_artifacts"] = refs
	normalized := workflowClone(plan)
	delete(normalized, "artifacts")
	return normalized, ""
}

func chatContextArtifactOverview(value M) M {
	keys := []string{}
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := []M{}
	for _, key := range keys {
		if len(fields) >= 20 {
			break
		}
		fields = append(fields, M{"path": "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1"), "bytes": len(workflowJSON(value[key]))})
	}
	if str(value, "kind") != chatProgramArtifactKind {
		// Keep all structural paths, including collections, alongside page
		// titles/counts. Bodies remain behind explicit readers.
		overview := chatContextOverview(value)
		overview["fields"] = fields
		pages := workflowRecords(overview["pages"])
		for _, page := range pages {
			delete(page, "excerpt")
		}
		overview["pages"] = pages
		overview["bytes"], overview["field_count"] = len(workflowJSON(value)), len(keys)
		return overview
	}
	return M{"fields": fields, "bytes": len(workflowJSON(value)), "field_count": len(keys)}
}

// The workflow journal remains the execution evidence; working memory is the
// addressable data plane shared by successive scripts. IDs are stable across
// collection/replay and SQL scope checks prevent access from another session.
func (q *request) chatProgramStoreArtifact(original M, id, title string, value M) M {
	session := q.previewSession(original)
	if !validUUID(id) {
		id = newID()
	}
	if len(workflowJSON(value)) > 32<<20 {
		fail(413, "Артефакт превышает 32 МиБ; разделите данные")
	}
	// Serialize quota writers without blocking foreign-key KEY SHARE locks.
	// chatSaveTaskUnderstanding publishes on another connection before this
	// transaction commits; FOR UPDATE would make it wait on its own executor.
	q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR NO KEY UPDATE", session)
	if num(q.one("SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1", session), "n") >= 1000 && len(q.rows("SELECT id FROM chat_context_items WHERE id=$1 AND session_id=$2", id, session)) == 0 {
		fail(422, "В сессии уже 1000 рабочих записей")
	}
	q.exec(`INSERT INTO chat_context_items(id,session_id,title,summary,value) VALUES($1,$2,$3,$4,$5) ON CONFLICT(id) DO NOTHING`, id, session, bounded(title, 200), "Артефакт пакетного выполнения; полные данные доступны скрипту через core.chat_context.read", workflowJSON(value))
	row := q.chatContextRecord(id, session, false)
	ref := pick(row, "id", "revision", "title")
	ref["reader"] = M{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": row["revision"], "full": true}}
	return ref
}

func (q *request) chatProgramStoreObservation(original, observation M) {
	if !validUUID(str(observation, "run_id")) || len(obj(observation, "artifact")) > 0 {
		return
	}
	observation["artifact"] = q.chatProgramStoreArtifact(original, str(observation, "run_id"), "Результат: "+str(observation, "tool_id"), M{
		"kind": chatProgramArtifactKind, "tool_id": observation["tool_id"], "status": observation["status"],
		"arguments": observation["arguments"], "result": observation["result"],
	})
}

// Deliberately omit content rather than excerpting XML, source text or rows.
// Small factual metadata plus a durable reference is enough to route scripts.
func chatProgramDataMetadata(value any) M {
	result := obj(M{"v": value}, "v")
	metadata := pick(result, "id", "revision", "file_id", "filename", "download_url", "preview_id", "status", "state", "changed", "saved_path", "total", "count", "offset", "next_offset", "has_more", "version", "sha256")
	for k, v := range metadata {
		switch x := v.(type) {
		case string:
			metadata[k] = bounded(x, 400)
		case bool, float64, int, int64, nil:
		default:
			delete(metadata, k)
		}
	}
	metadata["bytes"] = len(workflowJSON(value))
	return metadata
}

func chatProgramModelObservations(rows []M) []M {
	out := make([]M, 0, len(rows))
	lastStage := -1
	for i, row := range rows {
		if row["status"] == "program_stage_completed" {
			lastStage = i
		}
	}
	for i, row := range rows {
		if boolean(row, "server_read") {
			// Mandatory original user instructions are not tool artifacts.
			out = append(out, workflowClone(row))
			continue
		}
		v := pick(row, "run_id", "tool_id", "name", "status", "execution", "artifact", "timezone")
		v["arguments"] = chatProgramDataMetadata(row["arguments"])
		v["result"] = chatProgramResultMetadata(row["result"])
		for _, key := range []string{"error", "errors", "issues", "instruction"} {
			if row[key] != nil {
				v[key] = chatObservationDigest(row[key])
			}
		}
		if i == lastStage {
			v["model_output"] = row["model_output"]
		}
		if len(obj(row, "artifact")) == 0 && validUUID(str(row, "run_id")) {
			v["reader"] = M{"tool_id": "core.execution.result", "arguments": M{"run_id": row["run_id"]}}
		}
		out = append(out, v)
	}
	return out
}

func (q *request) chatProgramEntryResult(entry, original M) any {
	if ref := obj(entry, "artifact"); len(ref) > 0 && entry["result"] == nil {
		row := q.chatContextRecord(str(ref, "id"), q.previewSession(original), false)
		if num(row, "revision") != num(ref, "revision") {
			fail(409, "Сохранённый результат программы изменился")
		}
		return obj(row, "value")["result"]
	}
	return entry["result"]
}
