package server

// Step results have stable, named references just like generated source data.
func chatProgramInputArtifacts(agent M) M {
	refs := workflowClone(obj(agent, "step_artifacts"))
	if refs == nil {
		refs = M{}
	}
	for key, value := range obj(agent, "program_artifacts") {
		refs[key] = value
	}
	return refs
}
func (q *request) chatProgramBindStepResult(agent, plan, artifact M, value any, original M) {
	step := str(plan, "execution_step_id")
	if step == "" {
		return
	}
	ref := workflowClone(artifact)
	path := "/result"
	payload := value
	result := obj(M{"value": value}, "value")
	if output, ok := result["model_output"]; ok && output != nil {
		path += "/model_output"
		payload = output
		facts := obj(M{"output": output}, "output")["facts"]
		switch facts.(type) {
		case M, map[string]any:
			path += "/facts"
			payload = facts
		default:
			// A sole saved working model is the useful step output, not an
			// extra wrapper around its reference. Resolve only this session.
			artifacts := workflowRecords(obj(M{"output": output}, "output")["artifacts"])
			if len(artifacts) == 1 && validUUID(str(artifacts[0], "id")) && num(artifacts[0], "revision") > 0 {
				target := artifacts[0]
				rows := q.rows("SELECT id,title,revision,value FROM chat_context_items WHERE id=$1 AND session_id=$2", target["id"], q.previewSession(original))
				if len(rows) == 1 && num(rows[0], "revision") == num(target, "revision") {
					path = str(target, "path")
					payload = chatContextPointer(obj(rows[0], "value"), path, nil, false)
					ref["id"], ref["revision"], ref["title"] = rows[0]["id"], rows[0]["revision"], rows[0]["title"]
					args := obj(obj(ref, "reader"), "arguments")
					args["id"], args["revision"] = ref["id"], ref["revision"]
				}
			}
		}
	}
	ref["path"], ref["step_id"] = path, step
	ref["structure"] = chatProgramResultStructure(payload)
	obj(obj(ref, "reader"), "arguments")["path"] = path
	refs := workflowClone(obj(agent, "step_artifacts"))
	if refs == nil {
		refs = M{}
	}
	refs[step] = ref
	agent["step_artifacts"] = refs
}
