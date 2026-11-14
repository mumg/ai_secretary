package server

const chatContextSaveValueInstruction = `Есть два разных вида рабочих записей. Смысловая модель (elements/relations/assumptions), план, заметки и произвольные данные сохраняются в value без validate_tool_id. Не добавляй второй уровень value. Готовые аргументы плагина сохраняются с validate_tool_id самого инструмента: value должен точно соответствовать его input_schema (например, для Mermaid это {source:"код Mermaid",...}, а не смысловая модель). core.chat_context.save не является целью собственной проверки. Если целевой контракт ещё не найден, сначала найди его; не выдумывай ID.`

// Validate the prospective full record before either INSERT or UPDATE. This
// uses the installed target's contract without executing it or granting access.
// Defaults declared by the active skills fill missing fields first, in place.
func (q *request) chatContextValidateForTool(args, candidate M, pins []M) {
	id := str(args, "validate_tool_id")
	if id == "" {
		return
	}
	if problem := chatContextValidationTargetProblem(args); problem != "" {
		fail(422, problem)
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
		fail(422, "Сохранение отклонено до записи; проверяется содержимое value по входному контракту "+id+": "+problem+". validate_tool_id нужен только для готовых аргументов выбранного инструмента. Смысловую модель, план и заметки сохраняйте в value без validate_tool_id; их нельзя передавать плагину как готовые аргументы.")
	}
}

func chatContextValidationTargetProblem(args M) string {
	if str(args, "validate_tool_id") == "core.chat_context.save" {
		return "validate_tool_id не может быть core.chat_context.save: это внешний контракт сохранения, а не формат содержимого value. Смысловую модель сохраните в value без validate_tool_id. Для готовых параметров плагина укажите ID самого плагинного инструмента и его input_schema."
	}
	return ""
}
