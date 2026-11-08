package server

import "strings"

func workflowSaveTool() M {
	return M{"id": "core.workflow.save", "name": "Сохранить повторяемую функцию", "version": 1, "builtin": true, "tool": true, "side_effects": true, "idempotent": true, "outputs": []string{"Далее"}, "icon": "/admin/assets/workflow-icons/core.review.svg", "llm_instructions": "Сохраняет параметризованный workflow для повторного вызова как инструмент. Используй, если пользователь хочет выполнять функцию одинаково в дальнейшем. Не запускает функцию и не включает автоматические триггеры. Для сохранения успешной пакетной программы из successful_programs используй граф core.trigger → core.chat_program → core.finish; parameters.plan среднего узла содержит полную программу, declarations, assertions, understanding, plan и call_budget. Параметризуй данные через input.parameters; отдельный запуск выполнит политику и согласования заново. Граф содержит core.trigger (object_type=chat), шаги из каталога и core.finish; connections — стандартный граф workflow. Параметры входа доступны в context и original; для передачи результата используй =context.tool_result, =context.review_answer.values. Сначала найди инструменты и изучи их контракты. Не встраивай секреты и реальные данные контактов в постоянную процедуру: объяви их входными параметрами. Все обращения к внешним источникам остаются инструментами, а не кодом в промпте.", "parameters_schema": toolObject(M{"name": M{"type": "string", "minLength": 1, "maxLength": 200}, "description": M{"type": "string", "maxLength": 2000}, "input_schema": M{"type": "object"}, "graph": M{"type": "object"}}, "name", "graph", "input_schema"), "output_schema": M{"type": "object"}, "writes": []string{"context.tool_result"}}
}
func (q *request) workflowFunctionComponents() []M {
	out := []M{}
	for _, d := range q.wfRows(`SELECT d.*,v.graph FROM wf_definitions d JOIN wf_versions v ON v.definition_id=d.id AND v.version=d.published_version WHERE d.callable AND d.deleted_at IS NULL ORDER BY d.id`) {
		effect := false
		for _, n := range workflowDecode(d["graph"]).Nodes {
			c := workflowEffectiveComponent(n)
			if boolean(c, "side_effects") || n.Type == "core.create_task" || n.Type == "core.create_assignment" {
				effect = true
			}
		}
		out = append(out, M{"id": "function:" + str(d, "id"), "name": d["name"], "description": d["description"], "version": d["published_version"], "builtin": true, "tool": true, "function_id": d["id"], "llm_instructions": "Сохранённая повторяемая функция. " + str(d, "description") + " Входные параметры передаются в context и original. Результат — контекст завершённого процесса. Ожидание ревью приостанавливает выполнение без LLM. Вызывай только если назначение функции соответствует поручению пользователя.", "parameters_schema": d["input_schema"], "output_schema": M{"type": "object"}, "side_effects": effect, "idempotent": !effect, "writes": []string{"context.tool_result"}, "outputs": []string{"Далее"}, "icon": "/admin/assets/workflow-icons/core.review.svg"})
	}
	return out
}
func (q *request) workflowSaveFunction(n workflowNode, env, step, run M) (string, []int) {
	if !q.workflowInternalToolApproved(n, env, step, run) {
		return "WAITING_REVIEW", []int{}
	}
	p := n.Parameters
	schema := obj(p, "input_schema")
	if str(schema, "type") != "object" {
		fail(422, "Function input schema must describe an object")
	}
	if _, err := workflowCompileSchema(schema); err != nil {
		fail(422, "Invalid function input schema")
	}
	graph := workflowDecode(p["graph"])
	q.validateWorkflow(graph)
	for _, node := range graph.Nodes {
		if node.Type == "core.trigger" && (len(workflowTriggerTypes(node)) != 1 || workflowTriggerTypes(node)[0] != "chat" || len(obj(node.Parameters, "action")) > 0) {
			fail(422, "Reusable function must use an unbound chat entry")
		}
	}
	if run["mode"] == "simulation" {
		obj(env, "context")["tool_result"] = M{"status": "simulated"}
		return "COMPLETED", []int{0}
	}
	graph = q.workflowPin(graph)
	id := "function." + str(step, "id")
	q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,enabled,callable,input_schema) VALUES($1,$2,$3,$4,1,false,true,$5) ON CONFLICT(id) DO NOTHING`, id, str(p, "name"), str(p, "description"), workflowJSON(graph), workflowJSON(schema))
	q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,1,$2) ON CONFLICT DO NOTHING`, id, workflowJSON(graph))
	obj(env, "context")["tool_result"] = M{"status": "saved", "workflow_id": id, "tool_id": "function:" + id, "automation_enabled": false}
	return "COMPLETED", []int{0}
}
func (q *request) workflowCallFunction(n workflowNode, env, step, run M) (string, []int) {
	if !q.workflowInternalToolApproved(n, env, step, run) {
		return "WAITING_REVIEW", []int{}
	}
	id := strings.TrimPrefix(n.Type, "function:")
	def := q.workflowDefinition(id)
	if !boolean(def, "callable") || def["deleted_at"] != nil || int(num(def, "published_version")) != n.TypeVersion {
		fail(409, "Reusable function version is unavailable")
	}
	op := obj(step, "operation")
	childID := str(op, "child_id")
	if childID == "" {
		args := workflowNodeParameters(n)
		for k, v := range args {
			args[k] = workflowParameter(v, env)
		}
		if !workflowValidateSchema(obj(def, "input_schema"), args) {
			fail(422, "Function arguments do not match its schema")
		}
		graph := workflowDecode(def["graph"])
		entry := ""
		for _, node := range graph.Nodes {
			if node.Type == "core.trigger" {
				if entry != "" {
					fail(422, "Reusable function requires one entry")
				}
				entry = node.ID
			}
		}
		childEnv := workflowClone(env)
		childEnv["original"] = args
		childEnv["context"] = workflowClone(args)
		child := q.workflowStart(def, graph, entry, childEnv, str(step, "id")+":function", str(run, "mode"), "chat", str(run, "object_id"), str(run, "sandbox_schema"), run["id"])
		childID = str(child, "id")
		q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(M{"kind": "function", "child_id": childID}))
	}
	child := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, childID)
	switch str(child, "state") {
	case "COMPLETED":
		obj(env, "context")["tool_result"] = obj(obj(child, "output"), "context")
		return "COMPLETED", []int{0}
	case "FAILED", "REJECTED", "CANCELLED":
		obj(env, "context")["tool_result"] = M{"status": child["state"]}
		return "COMPLETED", []int{0}
	}
	q.wfExec(`UPDATE wf_steps SET next_at=now()+interval '2 seconds',operation=jsonb_set(operation,'{retry_base}',to_jsonb(attempts)) WHERE id=$1`, step["id"])
	return "WAITING_CHILDREN", []int{}
}
