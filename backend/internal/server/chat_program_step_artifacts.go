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
		}
		// The model needs the actual saved value's shape, even when the return
		// includes a factual summary alongside its sole working-model reference.
		out := obj(M{"output": output}, "output")
		artifacts := workflowRecords(out["artifacts"])
		target := M{}
		if len(artifacts) == 1 {
			target = artifacts[0]
		} else if len(artifacts) == 0 {
			metadata := obj(out, "facts")
			if len(metadata) == 0 {
				metadata = out
			}
			target = M{"id": metadata["saved_id"], "revision": metadata["revision"]}
		}
		if selected, body, ok := q.chatProgramSavedModelReference(target, original); ok {
			ref, payload, path = selected, body, str(selected, "path")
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

func (q *request) chatProgramSavedModelReference(target, original M) (ref M, value any, ok bool) {
	defer func() {
		if p := recover(); p != nil {
			if e, yes := p.(apiError); yes && e.Status < 500 {
				ref, value, ok = nil, nil, false
			} else {
				panic(p)
			}
		}
	}()
	if !validUUID(str(target, "id")) || num(target, "revision") <= 0 {
		return nil, nil, false
	}
	rows := q.rows("SELECT id,title,revision,value FROM chat_context_items WHERE id=$1 AND session_id=$2", target["id"], q.previewSession(original))
	if len(rows) != 1 || num(rows[0], "revision") != num(target, "revision") {
		return nil, nil, false
	}
	path := str(target, "path")
	value = chatContextPointer(obj(rows[0], "value"), path, nil, false)
	ref = pick(rows[0], "id", "revision", "title")
	ref["path"] = path
	ref["reader"] = M{"tool_id": "core.chat_context.read", "arguments": M{"id": ref["id"], "revision": ref["revision"], "path": path, "full": true}}
	return ref, value, true
}
