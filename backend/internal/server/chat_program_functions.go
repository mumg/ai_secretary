package server

// Stored functions keep the program inside the existing workflow graph contract.
// This component is not a tool: its only external interface remains tools.call.
func chatProgramComponent() M {
	return M{"id": "core.chat_program", "name": "Выполнить сохранённую программу чата", "version": 1, "builtin": true, "side_effects": true, "idempotent": false, "icon": "/admin/assets/workflow-icons/core.javascript.svg", "outputs": []string{"Далее"}, "parameters_schema": toolObject(M{"plan": M{"type": "object"}}, "plan"), "writes": []string{"context.tool_result"}, "llm_instructions": "Исполняет ранее успешную пакетную программу. parameters.plan содержит program, declarations, assertions, understanding, plan, call_budget. Входные параметры повторяемой функции доступны как input.parameters. Перед сохранением параметризуй данные, сохрани объявления и проверки; не включай личные данные в код."}
}
func (q *request) workflowChatProgram(n workflowNode, env, step, run M) (string, []int) {
	c := obj(env, "context")
	if str(c, "_program_step") != str(step, "id") {
		if c["_program_arguments"] == nil {
			c["_program_arguments"] = workflowClone(obj(env, "original"))
		}
		c["_program_step"] = step["id"]
		// Never let a saved function substitute its own request or permissions.
		original := q.get("chat_requests", str(run, "object_id"))
		input := q.chatTimeInput(M{"parameters": workflowClone(obj(c, "_program_arguments")), "user_request": original["query"], "object_context": original["object_context"], "attached_files": q.chatFileContext(original), "user_updates": original["user_updates"]})
		agent := M{"turn": 0, "observations": []M{}, "skills": q.chatWorkingSkills(original), "program_function": true}
		if state := obj(c, "_chat_permissions"); len(state) > 0 {
			agent["permissions"] = workflowClone(state)
		}
		c["tool_agent"] = agent
		env["original"] = original
		if problem := q.chatProgramAccept(obj(n.Parameters, "plan"), input, agent, original, original, q.toolCatalog()); problem != "" {
			fail(422, problem)
		}
	}
	return q.workflowChatAnswer(n, env, step, run)
}

// The session boundary is checked in SQL. Only completed programs are reusable;
// their source is a candidate for explicit saving, never an implicit permission.
func (q *request) chatSuccessfulPrograms(original M) []M {
	if !validUUID(str(original, "session_id")) {
		return []M{}
	}
	rows := q.wfRows(`SELECT DISTINCT ON (s.input->'context'->'tool_agent'->'program'->>'revision')
 s.input->'context'->'tool_agent'->'program'->'plan' AS plan,s.input->'context'->'tool_agent'->'program'->'source_artifact' AS source,r.object_id AS request_id,s.updated_at
 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id JOIN chat_requests c ON c.id::text=r.object_id
 WHERE c.session_id=$1 AND c.id<>$2 AND s.input->'context'->'tool_agent'->'program'->>'verified'='true'
 ORDER BY s.input->'context'->'tool_agent'->'program'->>'revision',s.updated_at DESC LIMIT 3`, original["session_id"], original["id"])
	for _, r := range rows {
		r["plan"] = pick(obj(r, "plan"), "understanding", "plan", "declarations")
		if len(obj(r, "source")) == 0 {
			r["source"] = M{"tool_id": "core.chat_context.list", "arguments": M{"query": "Программа пакетного выполнения"}}
		}
		r["instruction"] = "Успешная программа этой сессии. Сохраняй через core.workflow.save только по явной просьбе; используй узел core.chat_program с parameters.plan и параметризуй личные данные через input.parameters."
	}
	return rows
}
