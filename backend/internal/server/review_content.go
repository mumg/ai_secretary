package server

import (
	"net/mail"
	"sort"
	"strconv"
	"strings"
)

type reviewFieldSpec struct {
	key, label, kind string
	editable         bool
}

var reviewFieldSpecs = []reviewFieldSpec{
	{"title", "Название", "text", true}, {"name", "Название", "text", true}, {"subject", "Тема", "text", true},
	{"recipients", "Получатели", "recipients", true}, {"to", "Получатели", "recipients", true},
	{"assignee_name", "Исполнитель", "text", true}, {"assignee_email", "Email исполнителя", "text", true},
	{"description", "Описание", "multiline", true}, {"summary", "Резюме", "multiline", true}, {"body", "Текст", "multiline", true},
	{"body_markdown", "Текст", "multiline", true}, {"bodyMarkdown", "Текст", "multiline", true}, {"content", "Содержание", "multiline", true},
	{"text", "Текст", "multiline", true}, {"expected_result", "Ожидаемый результат", "multiline", true},
	{"due_at", "Срок", "datetime", true}, {"priority", "Приоритет", "priority", true},
	{"evidence", "Основание", "multiline", false}, {"conclusion", "Вывод", "multiline", true},
	{"decisions", "Решения", "lines", true}, {"agreements", "Договорённости", "lines", true},
}
var reviewHiddenContainers = map[string]bool{"model": true, "original": true, "event": true, "source": true, "previous": true, "existing_tasks": true, "settings": true, "metadata": true, "headers": true, "raw_headers": true, "credentials": true, "assignment_signals": true}

// The approval UI receives business content separately from the execution context.
// Its edit endpoint can address only these exact fields, never IDs or service state.
func reviewContentFields(payload M, editable bool) []M {
	fields := []M{}
	var walk func(M, []string, int)
	walk = func(value M, path []string, depth int) {
		if depth > 5 || len(fields) >= 100 {
			return
		}
		for _, spec := range reviewFieldSpecs {
			v, ok := value[spec.key]
			if !ok {
				continue
			}
			if v != nil {
				if spec.kind == "recipients" || spec.kind == "lines" {
					valid := false
					switch values := v.(type) {
					case []string:
						valid = true
					case []any:
						valid = len(stringsArray(values)) == len(values)
					}
					if !valid {
						continue
					}
				} else if _, ok := v.(string); !ok {
					continue
				}
			}
			p := append(append([]string{}, path...), spec.key)
			fields = append(fields, M{"path": p, "label": spec.label, "type": spec.kind, "value": v, "editable": editable && spec.editable})
		}
		keys := []string{}
		for key, v := range value {
			if reviewHiddenContainers[key] {
				continue
			}
			switch v.(type) {
			case M, map[string]any, []any:
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		for _, key := range keys {
			p := append(append([]string{}, path...), key)
			if items, ok := value[key].([]any); ok {
				for index, item := range items {
					var child M
					switch v := item.(type) {
					case M:
						child = v
					case map[string]any:
						child = M(v)
					}
					if child != nil {
						walk(child, append(append([]string{}, p...), strconv.Itoa(index)), depth+1)
					}
				}
			} else {
				walk(obj(value, key), p, depth+1)
			}
		}
	}
	walk(payload, nil, 0)
	return fields
}
func reviewContentTitle(title string, payload M) string {
	if title != "Подтвердите объект" && strings.TrimSpace(title) != "" {
		return title
	}
	for _, kind := range []string{"task", "assignment", "outgoing", "mail", "result", "meeting_result"} {
		for _, key := range []string{"title", "subject", "name"} {
			if value := str(obj(payload, kind), key); value != "" {
				return value
			}
		}
	}
	return title
}
func (q *request) publicLegacyReview(item M) M {
	item["source"] = q.reviewSource(item, nil)
	item["fields"] = reviewContentFields(obj(item, "payload"), item["status"] == "PENDING")
	return item
}
func reviewFieldValue(payload M, path []string, value any) M {
	if len(path) > 0 && path[0] == "proposed_calendar_event" {
		fail(422, "Параметры встречи задаются действием и не редактируются в подтверждении")
	}
	found := M{}
	for _, field := range reviewContentFields(payload, true) {
		if hash(field["path"]) == hash(path) {
			found = field
			break
		}
	}
	if len(found) == 0 || !boolean(found, "editable") {
		fail(422, "Это поле нельзя редактировать в рецензии")
	}
	kind := str(found, "type")
	if kind == "recipients" || kind == "lines" {
		values, ok := value.([]any)
		if !ok || len(values) > 200 {
			fail(422, "Ожидается список строк")
		}
		for _, v := range values {
			if text, ok := v.(string); !ok || len(text) > 20000 {
				fail(422, "Некорректное значение поля")
			}
		}
		if kind == "recipients" {
			if len(values) == 0 {
				fail(422, "Укажите получателя")
			}
			for _, v := range values {
				address := v.(string)
				parsed, err := mail.ParseAddress(address)
				if err != nil || parsed.Address != address || !strings.Contains(address, "@") {
					fail(422, "Некорректный адрес получателя")
				}
			}
		}
	} else if value != nil {
		text, ok := value.(string)
		if !ok || len(text) > 200000 {
			fail(422, "Некорректное значение поля")
		}
		if (path[len(path)-1] == "title" || path[len(path)-1] == "subject") && (strings.TrimSpace(text) == "" || len([]rune(text)) > 500) {
			fail(422, "Укажите название до 500 символов")
		}
		if kind == "priority" && !setOf([]string{"LOW", "NORMAL", "HIGH", "CRITICAL"})[text] {
			fail(422, "Некорректный приоритет")
		}
		if kind == "datetime" && timestamp(text) == nil {
			fail(422, "Некорректный срок")
		}
	} else if path[len(path)-1] == "title" || path[len(path)-1] == "subject" || kind == "priority" {
		fail(422, "Поле обязательно")
	}
	next := workflowClone(payload)
	var target any = next
	for _, key := range path[:len(path)-1] {
		switch value := target.(type) {
		case M:
			target = value[key]
		case map[string]any:
			target = value[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(value) {
				fail(422, "Некорректное поле")
			}
			target = value[index]
		default:
			fail(422, "Некорректное поле")
		}
	}
	switch current := target.(type) {
	case M:
		current[path[len(path)-1]] = value
	case map[string]any:
		current[path[len(path)-1]] = value
	default:
		fail(422, "Некорректное поле")
	}

	return next
}
func (s *Server) reviewContentRoutes() {
	s.route("PUT /api/v1/review/{id}/field", true, func(q *request) any {
		id := q.id("id")
		body := q.body()
		path := stringsArray(body["path"])
		if len(path) == 0 {
			fail(422, "Укажите поле")
		}
		if _, ok := body["value"]; !ok {
			fail(422, "Укажите значение")
		}
		rows := q.wfRows(`SELECT * FROM wf_reviews WHERE id=$1`, id)
		if len(rows) > 0 {
			item := rows[0]
			run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, item["run_id"])
			item = q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1 FOR UPDATE`, id)
			if item["state"] != "PENDING" || setOf([]string{"CANCELLED", "REJECTED", "COMPLETED"})[str(run, "state")] {
				fail(409, "Рецензия больше не редактируется")
			}
			if num(body, "revision") != num(item, "revision") {
				fail(409, "Содержимое изменилось в другом окне. Откройте рецензию заново.")
			}
			before := obj(item, "envelope")
			env := workflowClone(before)
			env["context"] = reviewFieldValue(obj(env, "context"), path, body["value"])
			validateWorkflowEnvelope(env)
			q.wfExec(`UPDATE wf_reviews SET envelope=$2,revision=revision+1,updated_at=now() WHERE id=$1`, id, workflowJSON(env))
			q.wfExec(`UPDATE wf_runs SET output=$2,updated_at=now() WHERE id=$1`, run["id"], workflowJSON(env))
			q.wfHistory(run["id"], item["step_id"], "", "review_edit", M{"review_id": id, "input": before, "output": env, "changes": workflowDiff(before, env)})
			return q.workflowPublicReview(q.wfOne(`SELECT * FROM wf_reviews WHERE id=$1`, id), run)
		}
		item := q.one(`SELECT * FROM review_items WHERE id=$1`, id)
		if item["run_id"] != nil {
			run := q.one(`SELECT state FROM workflow_runs WHERE id=$1 FOR UPDATE`, item["run_id"])
			if run["state"] != "WAITING_REVIEW" {
				fail(409, "Процесс больше не ожидает рецензию")
			}
		}
		item = q.one(`SELECT * FROM review_items WHERE id=$1 FOR UPDATE`, id)
		if item["status"] != "PENDING" {
			fail(409, "Рецензия больше не редактируется")
		}
		if num(body, "revision") != num(item, "revision") {
			fail(409, "Содержимое изменилось в другом окне. Откройте рецензию заново.")
		}
		payload := reviewFieldValue(obj(item, "payload"), path, body["value"])
		candidate := copyMap(item)
		candidate["payload"] = payload
		validateReview(candidate)
		q.exec(`UPDATE review_items SET payload=$2,revision=revision+1 WHERE id=$1`, id, workflowJSON(payload))
		return q.publicLegacyReview(q.one(`SELECT * FROM review_items WHERE id=$1`, id))
	})
}
