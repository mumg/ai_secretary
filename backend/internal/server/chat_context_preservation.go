package server

import (
	"fmt"
	"strings"
)

// Callers choose invariant paths; the host does not assume any document format.
func chatContextPreservationSchema() M {
	return toolObject(M{
		"id":       M{"type": "string", "format": "uuid"},
		"revision": M{"type": "integer", "minimum": 1},
		"paths": M{"type": "array", "minItems": 1, "maxItems": 2048,
			"items": M{"type": "string", "maxLength": 200}},
	}, "id", "revision", "paths")
}

func chatContextPreservationProblem(source, candidate M, paths []string) (problem string) {
	current := ""
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(apiError); ok && e.Status < 500 {
				problem = fmt.Sprintf("Защищённое поле %q отсутствует или его путь некорректен", current)
			} else {
				panic(p)
			}
		}
	}()
	if len(paths) == 0 || len(paths) > 2048 {
		return "Укажите от 1 до 2048 защищённых путей"
	}
	for _, current = range paths {
		if current != "" && !strings.HasPrefix(current, "/") {
			return "Для защищённого поля нужен JSON Pointer"
		}
		before := chatContextPointer(source, current, nil, false)
		after := chatContextPointer(candidate, current, nil, false)
		if hash(before) != hash(after) {
			return fmt.Sprintf("Защищённое поле %q изменено; сохраните исходное содержимое при изменении оформления", current)
		}
	}
	return ""
}

func (q *request) chatContextCheckPreservedFields(args, candidate M, session string) {
	_, exists := args["preserve"]
	if !exists {
		return
	}
	guard := obj(args, "preserve")
	if problem := workflowSchemaProblem(chatContextPreservationSchema(), guard); problem != "" {
		fail(422, "Некорректная защита содержимого: "+problem)
	}
	source := q.chatContextRecord(str(guard, "id"), session, false)
	if num(source, "revision") != num(guard, "revision") {
		fail(409, "Версия исходника защищённых полей изменилась; прочитайте актуальную запись")
	}
	if problem := chatContextPreservationProblem(obj(source, "value"), candidate, stringsArray(guard["paths"])); problem != "" {
		fail(422, "Сохранение отклонено: "+problem)
	}
}
