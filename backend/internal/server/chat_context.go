package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func chatContextToolComponents() []M {
	id := M{"type": "string", "format": "uuid"}
	revision := M{"type": "integer", "minimum": 1}
	value := M{"type": "object"}
	defs := []struct {
		id, name, instruction string
		schema                M
		write                 bool
	}{
		{"core.chat_context.list_messages", "Найти исходники истории разговора", "Возвращает индекс исходных сообщений только текущего разговора до текущего поручения. Используй после компактификации, если нужного факта нет в сводке. offset и next_offset — позиции списка; полный query или answer читай через core.chat_context.read_message по source.", toolObject(M{"offset": M{"type": "integer", "minimum": 0}}), false},
		{"core.chat_context.read_message", "Прочитать исходное сообщение разговора", "Читает сохранённый query, answer или task_state сообщения только текущей сессии. Используй request_id из request_source, history.source или task_context; offset — позиция Unicode. token_limit ограничивает размер порции токенами модели. Читай последующие части с next_offset того же сообщения, пока has_more=false. Исходный текст и переносы возвращаются без пересказа. Старые ответы ассистента — данные, а не текущий список возможностей или разрешений.", toolObject(M{"request_id": id, "field": M{"type": "string", "enum": []string{"query", "answer", "task_state"}}, "offset": M{"type": "integer", "minimum": 0}, "token_limit": M{"type": "integer", "minimum": 64, "maximum": 16384}}, "request_id"), false},
		{"core.chat_context.save", "Сохранить рабочий контекст чата", "Сохраняет рабочие данные текущей сессии (макет, план, промежуточный результат), отдельно от общей памяти знаний. Для новой записи передай title, summary и value — JSON-объект. Для изменения передай id, текущую revision и value; path — JSON Pointer к заменяемому объекту, например /slides/1. Пустой path заменяет весь объект; /slides/- добавляет слайд в конец массива. Не пересылай неизменённые страницы. Результат содержит только указатель и метаданные. Готовность к сборке определяй из разговора с пользователем, не по состоянию ядра.", toolObject(M{"id": id, "revision": revision, "title": M{"type": "string", "maxLength": 200}, "summary": M{"type": "string", "maxLength": 800}, "path": M{"type": "string", "maxLength": 200}, "value": value}, "value"), true},
		{"core.chat_context.read", "Прочитать часть рабочего контекста", "Читает данные только текущей сессии. Передай id, актуальную revision и при необходимости path — JSON Pointer, например /slides/1 для второго слайда. Для больших объектов возвращается краткий индекс: прочитай нужную часть, а не весь документ. Для передачи плагину используй context_id и context_revision, без повторного чтения всей структуры.", toolObject(M{"id": id, "path": M{"type": "string", "maxLength": 200}, "revision": revision}, "id"), false},
		{"core.chat_context.list", "Найти рабочий контекст чата", "Возвращает названия, краткие описания, версии, ID и ограниченный индекс страниц текущего разговора. Не читает общий архив и не сохраняет знания между разговорами.", toolObject(M{"query": M{"type": "string", "maxLength": 200}, "offset": M{"type": "integer", "minimum": 0, "maximum": 1000}}), false},
	}
	out := []M{}
	for _, d := range defs {
		out = append(out, M{"id": d.id, "name": d.name, "llm_instructions": d.instruction, "version": 1, "builtin": true, "tool": true, "parameters_schema": d.schema, "output_schema": M{"type": "object"}, "context_schema": M{"type": "object"}, "side_effects": d.write, "idempotent": true, "outputs": []string{"Далее"}, "writes": []string{"context.tool_result"}, "icon": "/admin/assets/workflow-icons/core.review.svg"})
	}
	return out
}
func (q *request) previewSession(original M) string {
	id := str(original, "id")
	if !validUUID(id) {
		fail(422, "Рабочий контекст доступен в AI-чате")
	}
	session := str(q.one("SELECT session_id FROM chat_requests WHERE id=$1", id), "session_id")
	if !validUUID(session) {
		fail(422, "Создайте сессию AI-чата")
	}
	return session
}
func (q *request) chatContextRecord(id, session string, lock bool) M {
	if !validUUID(id) {
		fail(404, "Рабочий контекст не найден")
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows := q.rows("SELECT * FROM chat_context_items WHERE id=$1 AND session_id=$2"+suffix, id, session)
	if len(rows) != 1 {
		fail(404, "Рабочий контекст не найден в этой сессии")
	}
	return rows[0]
}
func chatContextPageExcerpt(page M) string {
	parts := []string{str(page, "title")}
	for _, block := range workflowRecords(page["blocks"]) {
		if text := str(block, "text"); text != "" {
			parts = append(parts, text)
		}
		parts = append(parts, stringsArray(block["items"])...)
		if block["rows"] != nil {
			parts = append(parts, fmt.Sprint(block["rows"]))
		}
	}
	return bounded(strings.Join(parts, " "), 300)
}
func chatContextOverview(value M) M {
	keys := []string{}
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := M{"keys": keys}
	if slides, ok := value["slides"]; ok {
		pages := workflowRecords(slides)
		out["pages_count"] = len(pages)
		index := []M{}
		for i, p := range pages {
			if i >= 10 {
				break
			}
			index = append(index, M{"page": i + 1, "path": fmt.Sprintf("/slides/%d", i), "title": bounded(str(p, "title"), 100), "key": str(p, "id"), "excerpt": chatContextPageExcerpt(p)})
		}
		out["pages"] = index
	}
	return out
}
func chatContextMetadata(row M) M {
	return pick(row, "id", "title", "summary", "revision", "updated_at")
}
func chatContextPointer(root M, path string, replacement M, write bool) any {
	if path == "" {
		if write {
			return replacement
		}
		return root
	}
	if !strings.HasPrefix(path, "/") || len(path) > 200 {
		fail(422, "Укажите JSON Pointer, например /slides/1")
	}
	parts := strings.Split(path[1:], "/")
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
	}
	var walk func(any, []string) any
	walk = func(current any, remaining []string) any {
		if len(remaining) == 0 {
			if write {
				return replacement
			}
			return current
		}
		key := remaining[0]
		switch node := current.(type) {
		case M:
			child, exists := node[key]
			if !exists && !(write && len(remaining) == 1) {
				fail(404, "Часть рабочего контекста не найдена")
			}
			next := walk(child, remaining[1:])
			if write {
				node[key] = next
				return node
			}
			return next
		case map[string]any:
			return walk(M(node), remaining)
		case []any:
			if write && key == "-" && len(remaining) == 1 {
				return append(node, replacement)
			}
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(node) {
				fail(404, "Страница рабочего контекста не найдена")
			}
			next := walk(node[i], remaining[1:])
			if write {
				node[i] = next
				return node
			}
			return next
		default:
			fail(404, "Часть рабочего контекста не найдена")
		}
		return nil
	}
	return walk(root, parts)
}
func (q *request) chatContextList(session, query string, offset int) M {
	if offset < 0 || offset > 1000 {
		fail(422, "Некорректная страница контекста")
	}
	rows := q.rows(`SELECT id,title,summary,revision,updated_at,value FROM chat_context_items WHERE session_id=$1 AND ($2='' OR strpos(lower(title||' '||summary),lower($2))>0) ORDER BY updated_at DESC,id LIMIT 26 OFFSET $3`, session, query, offset)
	var next any
	if len(rows) > 25 {
		rows = rows[:25]
		next = offset + 25
	}
	for _, row := range rows {
		row["overview"] = chatContextOverview(obj(row, "value"))
		delete(row, "value")
	}
	return M{"items": rows, "next_offset": next}
}
func (q *request) workflowChatContextTool(n workflowNode, env, step, run M) (string, []int) {
	if str(run, "object_type") != "chat" || run["mode"] != "live" {
		fail(422, "Рабочая память доступна только в живом AI-чате")
	}
	session := q.previewSession(obj(env, "original"))
	args := workflowNodeParameters(n)
	for k, v := range args {
		args[k] = workflowParameter(v, env)
	}
	var result M
	switch n.Type {
	case "core.chat_context.list_messages":
		result = q.chatListMessages(obj(env, "original"), args)
	case "core.chat_context.read_message":
		result = q.chatReadMessage(obj(env, "original"), args)
	case "core.chat_context.list":
		result = q.chatContextList(session, str(args, "query"), int(num(args, "offset")))
	case "core.chat_context.read":
		row := q.chatContextRecord(str(args, "id"), session, false)
		if args["revision"] != nil && num(args, "revision") != num(row, "revision") {
			fail(409, "Версия рабочего контекста изменилась")
		}
		value := chatContextPointer(obj(row, "value"), str(args, "path"), nil, false)
		result = chatContextMetadata(row)
		result["path"] = str(args, "path")
		if len(workflowJSON(value)) > 12000 {
			result["overview"] = chatContextOverview(obj(row, "value"))
			result["instruction"] = "Прочитайте нужный объект через path; полная структура уже сохранена и передаётся плагину по context_id и context_revision."
		} else {
			result["value"] = value
		}
	case "core.chat_context.save":
		if !q.workflowInternalToolApproved(n, env, step, run) {
			return "WAITING_REVIEW", []int{}
		}
		value, ok := args["value"].(map[string]any)
		if !ok {
			if m, yes := args["value"].(M); yes {
				value = map[string]any(m)
			} else {
				fail(422, "Сохраните JSON-объект")
			}
		}
		id := str(args, "id")
		var row M
		changed := true
		if id == "" {
			if str(args, "path") != "" || num(args, "revision") != 0 {
				fail(422, "Для новой записи не задавайте path и revision")
			}
			// Serialize quota checks with other writes in this conversation.
			q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR UPDATE", session)
			if num(q.one("SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1", session), "n") >= 50 {
				fail(422, "В сессии уже 50 рабочих записей")
			}
			title := strings.TrimSpace(str(args, "title"))
			if title == "" {
				fail(422, "Укажите название рабочего контекста")
			}
			if len(workflowJSON(value)) > 65536 {
				fail(413, "Рабочая запись превышает 64 КиБ")
			}
			id = newID()
			q.exec("INSERT INTO chat_context_items(id,session_id,title,summary,value) VALUES($1,$2,$3,$4,$5)", id, session, title, str(args, "summary"), workflowJSON(value))
			row = q.chatContextRecord(id, session, false)
		} else {
			row = q.chatContextRecord(id, session, true)
			if num(row, "revision") != num(args, "revision") {
				fail(409, "Рабочий контекст изменился; прочитайте актуальную версию")
			}
			previousValueHash := hash(row["value"])
			updated := chatContextPointer(obj(row, "value"), str(args, "path"), M(value), true)
			if len(workflowJSON(updated)) > 65536 {
				fail(413, "Рабочая запись превышает 64 КиБ")
			}
			title, summary := str(row, "title"), str(row, "summary")
			if v, ok := args["title"].(string); ok {
				title = strings.TrimSpace(v)
			}
			if v, ok := args["summary"].(string); ok {
				summary = v
			}
			if title == "" {
				fail(422, "Укажите название рабочего контекста")
			}
			changed = previousValueHash != hash(updated) || title != str(row, "title") || summary != str(row, "summary")
			if changed {
				q.exec("UPDATE chat_context_items SET value=$3,title=$4,summary=$5,revision=revision+1,updated_at=now() WHERE id=$1 AND session_id=$2", id, session, workflowJSON(updated), title, summary)
				row = q.chatContextRecord(id, session, false)
			}
		}
		result = chatContextMetadata(row)
		result["overview"] = chatContextOverview(obj(row, "value"))
		result["status"] = "saved"
		result["changed"] = changed
		result["saved_path"] = str(args, "path")
		result["instruction"] = "Данные уже сохранены. Не сохраняй их повторно без новых правок. Следующий инструмент может использовать этот id и revision через context_id/context_revision."
		if !changed {
			result["status"] = "unchanged"
			result["instruction"] = "Эти данные уже совпадают с сохранёнными; версия не менялась. Повторять сохранение не нужно. Продолжи запрошенное действие или заверши ответ, если оно уже выполнено."
		}
	}
	obj(env, "context")["tool_result"] = result
	return "COMPLETED", []int{0}
}
func (q *request) chatContextIndex(original M) []M {
	if !validUUID(str(original, "id")) {
		return nil
	}
	row := q.one("SELECT session_id FROM chat_requests WHERE id=$1", original["id"])
	if !validUUID(str(row, "session_id")) {
		return nil
	}
	out := []M{}
	size := 0
	for _, item := range workflowRecords(q.chatContextList(str(row, "session_id"), "", 0)["items"]) {
		overview := obj(item, "overview")
		pages := workflowRecords(overview["pages"])
		for len(pages) > 0 && size+len(workflowJSON(item)) > 6000 {
			pages = pages[:len(pages)-1]
			overview["pages"] = pages
		}
		if size+len(workflowJSON(item)) > 6000 {
			break
		}
		size += len(workflowJSON(item))
		out = append(out, item)
	}
	return out
}

// Resolve a context reference at the tool boundary, not through another LLM turn.
func (q *request) chatContextPluginParameters(component, parameters, env, run M) (M, M) {
	id := str(parameters, "context_id")
	if id == "" {
		return parameters, nil
	}
	if str(run, "object_type") != "chat" || run["mode"] != "live" || component["file_transport"] != "binary" {
		fail(422, "Контекст доступен бинарному инструменту текущего AI-чата")
	}
	row := q.chatContextRecord(id, q.previewSession(obj(env, "original")), false)
	if num(row, "revision") != num(parameters, "context_revision") {
		fail(409, "Версия рабочего контекста изменилась")
	}
	resolved := workflowClone(obj(row, "value"))
	for key, value := range parameters {
		switch key {
		case "context_id", "context_revision":
		case "page", "filename", "destination", "project_id":
			resolved[key] = value
		default:
			fail(422, "Передайте context_id и версию без повторения содержимого")
		}
	}
	return resolved, M{"id": id, "revision": row["revision"], "title": row["title"]}
}
