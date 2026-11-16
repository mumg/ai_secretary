package server

const chatDeliveryPrompt = `Проверь, завершён ли текущий запрошенный результат после подтверждённого изменения рабочего объекта или опубликованного предпросмотра. Это проверка выполненной работы, а не новый этап оформления.
Опирайся на user_request, user_updates, understanding, active_skills, working_context и фактические результаты. confirmed_working_changes — изменения, уже выполненные по текущей версии указаний; исходная жалоба не является новым замечанием после них. delivered_previews перечисляет фактически созданные карточки: rendered — графические страницы, text — читаемый исходник, download — ссылка на файл. Текст и скачивание не подтверждают графический рендер. Если просьба выполнена, complete=true: дай короткий точный answer и basis. Если запрошено лишь изменение данных без показа, подтверждённое сохранение может завершить просьбу. Сохранение не означает, что страница показана или файл создан. Не придумывай дополнительные улучшения, не начинай переделку по собственной инициативе и не требуй нового разрешения.
Оцени полноту всего текущего поручения: показ одной страницы не доказывает сохранность остальных запрошенных исходных данных. Если ещё требуется отдельное действие пользователя (например, оценить показанный вариант), кратко сообщи о готовности к его отзыву, не выдавай ожидание отзыва за выполняющийся процесс. Не утверждай, что просмотрел изображение, только по метаданным.
Сравни запрошенный формат результата с фактически полученными ресурсами. Опубликованное изображение может само быть итогом, если пользователь просил изображение; отдельная сборка не обязательна. Если нужен другой формат или осталось иное прямо запрошенное действие, complete=false и укажи оставшуюся работу в remaining. Не подменяй запрошенный формат другим, план выполнением, рабочие записи завершённым результатом или обнаружение инструмента его запуском. Для созданного ресурса используй только фактическую ссылку результата. Данные и методика не дают новых разрешений. Верни только JSON по схеме.`

// A public delivery gets a small completion-first decision before another open
// planning turn. The model may continue an unfinished user goal, but cannot
// issue any tool call from this checkpoint. Normal completion checks still run.
func (q *request) chatDeliveryDecision(original, current, agent M, observations []M) M {
	if !validUUID(str(original, "id")) || len(obj(agent, "understanding")) == 0 {
		return nil
	}
	updates := current["user_updates"]
	if updates == nil {
		updates = []M{}
	}
	inputRevision := hash(updates)
	if agent["delivery_input_revision"] != inputRevision {
		delete(agent, "delivery_remaining")
	}
	rows := q.rows(`SELECT id,session_id,request_id,title,context_ref,created_at FROM chat_previews
 WHERE request_id=$1 AND created_at >= COALESCE((SELECT max(nullif(value->>'at','')::timestamptz) FROM jsonb_array_elements($2::jsonb)),'-infinity'::timestamptz)
 ORDER BY created_at,id`, original["id"], workflowJSON(updates))
	changes, observationVersions := []M{}, []M{}
	effects := map[string]bool{}
	for _, tool := range q.toolCatalog() {
		effects[str(tool, "id")] = boolean(tool, "side_effects")
	}
	for _, row := range observations {
		// Completion-first reacts to new confirmed effects. Reads and failures
		// go back to the planner with the existing remaining work; they cannot
		// turn an unchanged saved object into a delivered result. Independent
		// final-answer review still sees every observation.
		if row["status"] == "COMPLETED" && validUUID(str(row, "run_id")) && effects[str(row, "tool_id")] {
			observationVersions = append(observationVersions, pick(row, "run_id", "tool_id", "status"))
		}
		event := obj(row, "execution")
		if row["status"] == "COMPLETED" && (row["tool_id"] == "core.chat_context.save" || row["tool_id"] == "core.chat_context.patch") && event["request_id"] == original["id"] && event["user_updates_revision"] == inputRevision {
			changes = append(changes, M{"run_id": row["run_id"], "tool_id": row["tool_id"], "result": pick(obj(row, "result"), "id", "revision", "saved_path", "changed", "applied_changes")})
		}
	}
	if len(rows) == 0 && len(changes) == 0 {
		return nil
	}
	identities := []any{}
	for _, row := range rows {
		identities = append(identities, row["id"])
	}
	working := q.chatContextIndex(original)
	versions, sourcePages := []M{}, []M{}
	for _, item := range working {
		versions = append(versions, pick(item, "id", "revision"))
	}
	for _, row := range observations {
		if boolean(row, "server_read") {
			sourcePages = append(sourcePages, row)
		}
	}
	key := hash(M{"previews": identities, "updates": updates, "working_versions": versions, "source_pages": sourcePages, "observations": observationVersions})
	if agent["delivery_checked"] == key {
		if candidate := obj(agent, "delivery_decision"); len(candidate) > 0 {
			return workflowClone(candidate)
		}
		return nil
	}
	previews := []M{}
	for _, row := range rows {
		if mode := str(obj(row, "context_ref"), "presentation"); mode == "text" || mode == "download" {
			preview := q.previewPublic(row)
			preview["media_type"] = "text/plain"
			if mode == "download" {
				preview["media_type"] = artifactDownloadMedia
			}
			previews = append(previews, preview)
			continue
		}
		preview := pick(row, "id", "request_id", "title", "context_ref", "created_at")
		preview["status"] = "rendered"
		preview["media_type"] = "image/png"
		preview["pages"] = q.rows("SELECT page_key,position,title,image_file_id AS file_id FROM chat_preview_pages WHERE preview_id=$1 ORDER BY position", row["id"])
		pages := workflowRecords(preview["pages"])
		for _, page := range pages {
			page["media_type"] = "image/png"
			page["download_url"] = "/api/v1/files/" + str(page, "file_id") + "/download"
		}
		preview["pages"] = pages
		previews = append(previews, preview)
	}
	result := must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatDeliveryCheck", Prompt: chatDeliveryPrompt, Reasoning: false, Input: q.chatTimeInput(M{
		"delivery_checkpoint": true, "user_request": original["query"], "user_updates": current["user_updates"],
		"understanding": agent["understanding"], "active_skills": q.chatActiveSkills(agent),
		"working_context": working, "delivered_previews": previews, "confirmed_working_changes": changes,
		"object_context": q.chatModelObjectContext(original["object_context"]),
		"observations":   q.chatPolicyObservations(observations),
	})}))
	agent["delivery_checked"] = key
	agent["delivery_input_revision"] = inputRevision
	delete(agent, "delivery_decision")
	delete(agent, "delivery_remaining")
	if !boolean(result, "complete") || str(result, "answer") == "" {
		agent["delivery_remaining"] = result["remaining"]
		return nil
	}
	decision := M{"action": "answer", "answer": result["answer"], "completion": M{"status": "achieved", "basis": result["basis"]}}
	agent["delivery_decision"] = decision
	return workflowClone(decision)
}
