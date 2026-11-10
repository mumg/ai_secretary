package server

// Validate the prospective full record before either INSERT or UPDATE. This
// uses the installed target's contract without executing it or granting access.
// Defaults declared by the active skills fill missing fields first, in place.
func (q *request) chatContextValidateForTool(args, candidate M, pins []M) {
	id := str(args, "validate_tool_id")
	if id == "" {
		return
	}
	var schema M
	for _, tool := range q.toolCatalog() {
		if str(tool, "id") == id {
			schema = obj(tool, "input_schema")
			break
		}
	}
	if len(schema) == 0 {
		fail(422, "Контракт validate_tool_id недоступен; найдите актуальный инструмент")
	}
	// A reference to another record must not satisfy a content validation.
	for _, name := range []string{"context_id", "context_revision", "context_patch"} {
		if _, present := candidate[name]; present {
			fail(422, "Проверяйте полное содержимое записи, без "+name)
		}
	}
	q.chatSkillArgumentDefaults(pins, schema, candidate)
	if problem := workflowSchemaProblem(schema, candidate); problem != "" {
		fail(422, "Сохранение отклонено до записи; контракт "+id+": "+problem)
	}
}
