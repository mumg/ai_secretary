package server

import (
	"regexp"
	"strings"
)

const calendarAvailabilityMissing = "Проверка занятости устарела или не найдена. Сначала вызови core.calendar.availability с проверенными email участников и периодом, затем передай возвращённый availability_id в core.calendar.common_slots. person_id из адресной книги не является availability_id. Не повторяй вызов с прежним ID. Для подбора времени встречи можно сразу использовать core.calendar.find_time."

var chatCalendarReferenceUUID = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

// Only provider results and explicit user references are candidates; a UUID
// from an unrelated tool (for example person_id) is never availability evidence.
// The persisted snapshot remains authoritative, including its expiry.
func (q *request) chatCalendarAvailabilityIDs(original M, observations []M) []string {
	candidates, seen := []string{}, map[string]bool{}
	add := func(id string) {
		id = strings.ToLower(id)
		if validUUID(id) && !seen[id] {
			seen[id] = true
			candidates = append(candidates, "calendar-availability:"+id)
		}
	}
	for _, observation := range observations {
		if str(observation, "tool_id") == "core.calendar.availability" && str(observation, "status") == "COMPLETED" {
			add(str(obj(observation, "result"), "availability_id"))
		}
	}
	references := str(original, "query")
	for _, row := range workflowRecords(original["history"]) {
		if str(row, "role") == "user" {
			references += "\n" + str(row, "content")
		}
	}
	for _, update := range workflowRecords(original["user_updates"]) {
		references += "\n" + str(update, "text")
	}
	for _, id := range chatCalendarReferenceUUID.FindAllString(references, 128) {
		add(id)
	}
	ids := []string{}
	if len(candidates) == 0 {
		return ids
	}
	fresh := map[string]bool{}
	for _, row := range q.wfRows(`SELECT id FROM wf_sessions WHERE id=ANY($1::text[]) AND updated_at>now()-interval '2 days'`, candidates) {
		fresh[str(row, "id")] = true
	}
	for _, key := range candidates {
		if fresh[key] {
			ids = append(ids, strings.TrimPrefix(key, "calendar-availability:"))
		}
	}
	return ids
}

// Expose the prerequisite instead of a consumer whose required reference is
// unavailable. Once read, constrain the consumer to the actual snapshot IDs.
func chatCalendarReferenceTools(catalog, available []M, ids []string) []M {
	if chatCatalogTool(available, "core.calendar.common_slots") == nil {
		return available
	}
	result := []M{}
	for _, tool := range available {
		if str(tool, "id") == "core.calendar.common_slots" {
			if len(ids) == 0 {
				continue
			}
			tool = workflowClone(tool)
			obj(obj(obj(tool, "input_schema"), "properties"), "availability_id")["enum"] = ids
		}
		result = append(result, tool)
	}
	for _, id := range []string{"core.calendar.find_time", "core.calendar.availability"} {
		if tool := chatCatalogTool(catalog, id); tool != nil && chatCatalogTool(result, id) == nil {
			result = append(result, tool)
		}
	}
	return result
}

func (q *request) chatCalendarReferenceProblem(id string, args M) string {
	if id != "core.calendar.common_slots" {
		return ""
	}
	key := "calendar-availability:" + strings.ToLower(str(args, "availability_id"))
	if len(q.wfRows(`SELECT id FROM wf_sessions WHERE id=$1 AND updated_at>now()-interval '2 days'`, key)) == 0 {
		return calendarAvailabilityMissing
	}
	args["availability_id"] = strings.ToLower(str(args, "availability_id"))
	return ""
}
