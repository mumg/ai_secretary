package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func inspectionFixture(t *testing.T) (*Server, M, string, M) {
	t.Helper()
	s, plugin, session, turn := previewFixture(t)
	policyJob(t, s, func(q *request) {
		manifest := obj(q.one(`SELECT package_manifest FROM plugin_installations WHERE id=$1`, plugin["id"]), "package_manifest")
		tools := workflowRecords(manifest["tools"])
		for _, tool := range tools {
			tool["requires_inspection"] = M{"tool_id": "inspect", "data_fields": []string{"slides", "theme"}}
		}
		tools = append(tools, M{"id": "inspect", "name": "Synthetic layout check", "instructions": "Check layout; ok confirms only the supplied content and revision", "version": 1,
			"input_schema": workflowClone(obj(tools[0], "input_schema")), "output_schema": toolObject(M{"ok": M{"type": "boolean"}}, "ok"), "side_effects": false, "idempotent": true})
		manifest["tools"] = tools
		q.exec(`UPDATE plugin_installations SET package_manifest=$2 WHERE id=$1`, plugin["id"], workflowJSON(manifest))
	})
	return s, plugin, session, turn
}

func TestChatInspectionRequiredBeforeRender(t *testing.T) {
	s, plugin, _, turn := inspectionFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
	args := M{"context_id": saved["id"], "context_revision": 1}
	tool := str(plugin, "id") + ":preview"
	run := previewRun(t, s, turn, tool, args)
	policyJob(t, s, func(q *request) {
		state := q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, run)
		errors := string(workflowJSON(q.wfRows(`SELECT error FROM wf_steps WHERE run_id=$1`, run)))
		if state["state"] != "FAILED" || !strings.Contains(errors, str(plugin, "id")+":inspect") {
			t.Fatal("render was queued without a successful inspection", state, errors)
		}
		if num(q.wfOne(`SELECT count(*) n FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2`, run, tool), "n") != 0 {
			t.Fatal("uninspected data reached plugin execution")
		}
	})
}

func TestChatInspectionTracksRevisionAndResolvedData(t *testing.T) {
	s, plugin, session, turn := inspectionFixture(t)
	value := previewSpec()
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
	args := M{"context_id": saved["id"], "context_revision": 1}
	previewRun(t, s, turn, str(plugin, "id")+":inspect", args)
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": true}}, 200)
	render := previewRun(t, s, turn, str(plugin, "id")+":preview", args)
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, render)["state"] != "WAITING" {
			t.Fatal("inspection did not allow its exact revision")
		}
		q.wfExec(`UPDATE wf_steps SET state='CANCELLED' WHERE run_id=$1 AND state='WAITING_PLUGIN'`, render)
	})
	value["theme"] = M{"font": "Synthetic Font"}
	contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "value": value})
	render = previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 2})
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, render)["state"] != "FAILED" {
			t.Fatal("old inspection authorized a changed revision")
		}
		if num(q.chatContextRecord(str(saved, "id"), session, false), "revision") != 2 {
			t.Fatal("guard mutated the saved source")
		}
	})
	previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 2, "context_patch": []M{{"op": "replace", "path": "/theme/font", "value": "Corrected Synthetic Font"}}})
	step = obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": true}}, 200)
	render = previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 3})
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, render)["state"] != "WAITING" {
			t.Fatal("inspection with an atomic patch did not authorize the new revision")
		}
	})
}

func TestChatInspectionPatchReturnsActualContextRevision(t *testing.T) {
	s, plugin, _, turn := inspectionFixture(t)
	// Strict raw output validation must not reject metadata added by the host.
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE plugin_installations SET package_manifest=jsonb_set(package_manifest,'{tools,2,output_schema,additionalProperties}','false') WHERE id=$1`, plugin["id"])
	})
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
	run := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1, "context_patch": []M{{"op": "replace", "path": "/theme/font", "value": "New Synthetic Font"}}})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": true}}, 200)
	policyJob(t, s, func(q *request) {
		result := obj(q.wfOne(`SELECT output#>'{context,tool_result}' AS result FROM wf_runs WHERE id=$1`, run), "result")
		ref := obj(result, "context_ref")
		if ref["id"] != saved["id"] || num(ref, "revision") != 2 || num(ref, "previous_revision") != 1 {
			t.Fatal("inspection hides the committed revision from the next model decision", result)
		}
		tool := chatCatalogTool(q.toolCatalog(), str(plugin, "id")+":inspect")
		if obj(obj(obj(tool, "output_schema"), "properties"), "context_ref")["type"] != "object" || !workflowValidateSchema(obj(tool, "output_schema"), result) {
			t.Fatal("model-facing contract omits or rejects the host context reference", tool["output_schema"], result)
		}
	})
}

func TestChatInspectionNegativeResultStillReturnsCommittedRevision(t *testing.T) {
	s, plugin, _, turn := inspectionFixture(t)
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": previewSpec()})
	run := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1, "context_patch": []M{{"op": "replace", "path": "/theme/font", "value": "New Synthetic Font"}}})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": false}}, 200)
	policyJob(t, s, func(q *request) {
		result := obj(q.wfOne(`SELECT output#>'{context,tool_result}' AS result FROM wf_runs WHERE id=$1`, run), "result")
		if boolean(result, "ok") || num(obj(result, "context_ref"), "revision") != 2 {
			t.Fatal("negative inspection hides the already committed patch", result)
		}
	})
}

func TestChatInspectionRejectsNegativeAndForeignEvidence(t *testing.T) {
	for _, variant := range []string{"negative", "later-negative", "foreign", "changed-data", "changed-package"} {
		t.Run(variant, func(t *testing.T) {
			s, plugin, _, turn := inspectionFixture(t)
			value := previewSpec()
			saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
			args := M{"context_id": saved["id"], "context_revision": 1}
			inspectionTurn := turn
			if variant == "foreign" {
				inspectionTurn = chatContextFixture(t, s, "", "Другой учебный разговор", false)
				other := contextSave(t, s, inspectionTurn, M{"title": "Другой макет", "value": value})
				args = M{"context_id": other["id"], "context_revision": 1}
			}
			previewRun(t, s, inspectionTurn, str(plugin, "id")+":inspect", args)
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": variant != "negative"}}, 200)
			if variant == "later-negative" {
				previewRun(t, s, inspectionTurn, str(plugin, "id")+":inspect", args)
				step = obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
				ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": false}}, 200)
			}
			policyJob(t, s, func(q *request) {
				if variant == "changed-data" {
					q.exec(`UPDATE chat_context_items SET value=jsonb_set(value,'{theme,font}','"Changed Synthetic Font"') WHERE id=$1`, saved["id"])
				}
				if variant == "changed-package" {
					q.exec(`UPDATE plugin_installations SET package_sha256=$2 WHERE id=$1`, plugin["id"], strings.Repeat("b", 64))
				}
			})
			render := previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 1})
			policyJob(t, s, func(q *request) {
				if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, render)["state"] != "FAILED" {
					t.Fatal("unrelated or unsuccessful inspection authorized rendering", variant)
				}
			})
		})
	}
}

func TestChatBatchCheckpointRequiresTheAcceptedExpectation(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебный макет должен сохранять исходные заметки", false)
	policyJob(t, s, func(q *request) {
		state := syntheticChatExecutionState()
		steps := workflowRecords(state["steps"])
		steps[0]["expected_result"] = "Original slide contents are preserved in notes"
		state["steps"] = steps
		step := chatExecutionPlanCurrent(state)
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding(), "batch_checkpoint": M{"step_id": step["id"], "plan_revision": state["revision"], "continuations": 3}}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: original["id"]}
		batch := M{"action": "batch", "execution_step_id": step["id"], "calls": []M{}, "finish": M{"action": "plan_next_batch", "instruction": "Continue planning"}}
		if problem := q.chatStepBatchAccept(batch, M{"original": original}, M{}, M{}, agent, original, q.toolCatalog(), live, "defer"); problem == "" {
			t.Fatal("runtime accepted another deferred checkpoint")
		}
		batch["finish"] = M{"action": "verify", "achievements": []string{"Two slides were saved"}}
		if problem := q.chatStepBatchAccept(batch, M{"original": original}, M{}, M{}, agent, original, q.toolCatalog(), live, "check"); problem != "" {
			t.Fatal(problem)
		}
		checks := stringsArray(obj(obj(agent, "step_batch"), "finish")["achievements"])
		if len(checks) != 2 || checks[1] != step["expected_result"] || len(stringsArray(obj(batch, "finish")["achievements"])) != 1 {
			t.Fatal("accepted content criterion was omitted or the model decision was mutated", checks)
		}
	})
}

func TestChatBatchVerifierSeesActualSavedNotes(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	value := previewSpec()
	slides := workflowRecords(value["slides"])
	for _, slide := range slides {
		slide["notes"] = "Only a generic disclaimer"
	}
	value["slides"] = slides
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
	checked := false
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, nil, nil, func(input M) any {
		checked = true
		evidence := workflowRecords(input["saved_context_evidence"])
		if len(evidence) != 1 || workflowRecords(obj(evidence[0], "value")["slides"])[0]["notes"] != "Only a generic disclaimer" {
			t.Error("verification received only save metadata rather than the actual notes", evidence)
		}
		checks := []M{}
		for _, criterion := range workflowRecords(input["achievements_to_verify"]) {
			status := "met"
			if criterion["achievement"] == "Original slide contents are preserved in notes" {
				status = "not_met"
			}
			checks = append(checks, M{"achievement_id": criterion["achievement_id"], "status": status, "evidence": "The saved notes contain only a disclaimer"})
		}
		return M{"checks": checks}
	})
	policyJob(t, s, func(q *request) {
		original := q.one(`SELECT * FROM chat_requests WHERE id=$1`, turn["id"])
		state := syntheticChatExecutionState()
		steps := workflowRecords(state["steps"])
		steps[0]["expected_result"] = "Original slide contents are preserved in notes"
		state["steps"] = steps
		step := chatExecutionPlanCurrent(state)
		agent := M{"execution_plan": state, "understanding": syntheticChatUnderstanding(), "observations": []M{{"tool_id": "core.chat_context.save", "status": "COMPLETED", "result": saved}}}
		batch := M{"action": "batch", "execution_step_id": step["id"], "calls": []M{}, "finish": M{"action": "verify", "achievements": []string{"Two slides were saved"}}}
		live := &chatLiveWriter{server: s, ctx: q.Context, id: original["id"]}
		if problem := q.chatStepBatchAccept(batch, M{"original": original}, M{}, M{}, agent, original, q.toolCatalog(), live, "notes_check"); problem != "" {
			t.Fatal(problem)
		}
		q.chatStepBatchSettle(agent, original)
		if !checked || boolean(obj(agent, "batch_verification"), "verified") || num(state, "cursor") != 0 {
			t.Fatal("save success bypassed the unmet content criterion", agent)
		}
	})
}

func TestChatBatchCannotDeferVerificationIndefinitely(t *testing.T) {
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "draft"}, "batch_verification_due": true}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	batch := M{"action": "batch", "execution_step_id": "draft", "calls": []M{{"tool_id": "core.application.capabilities", "arguments": M{}}}, "finish": M{"action": "plan_next_batch", "instruction": "Plan the next batch again"}}
	if workflowValidateSchema(schema, batch) {
		t.Fatal("planner can defer the due achievement checkpoint again")
	}
	batch["finish"] = M{"action": "verify", "achievements": []string{"The draft preserves the original source notes"}}
	if problem := workflowSchemaProblem(schema, batch); problem != "" {
		t.Fatal("checkpoint cannot include needed corrective calls", problem)
	}
}

func TestChatBatchMandatoryVerificationDoesNotOfferBlocked(t *testing.T) {
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "draft"}, "batch_verification_due": true, "batch_verification": M{"verified": false}}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	answer := M{"action": "answer", "answer": "The file is ready.", "completion": M{"status": "blocked", "basis": "An earlier inspection failed"}}
	if workflowValidateSchema(schema, answer) {
		t.Fatal("an old negative check exposes blocked as a way around the mandatory batch review")
	}
}

func TestChatBatchContinuationReachesRequiredCheckpoint(t *testing.T) {
	testChatBatchContinuationCheckpoint(t, false)
}

func TestChatBatchMandatoryVerificationRejectsAnswerAtDispatch(t *testing.T) {
	testChatBatchContinuationCheckpoint(t, true)
}

func testChatBatchContinuationCheckpoint(t *testing.T, bypass bool) {
	s := testServer(t)
	stage := 0
	wantStages := 4
	if bypass {
		wantStages++
	}
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "planning" {
			return M{"action": "plan", "understanding": syntheticChatUnderstanding(), "execution_plan": []M{{"id": "catalog", "title": "Read three catalog sections", "expected_result": "All three catalog sections are read"}}}
		}
		if input["pipeline_phase"] == "assessment" {
			return M{"action": "answer", "answer": "Три раздела прочитаны.", "completion": M{"status": "achieved", "basis": "Completed tool results and the required checkpoint"}}
		}
		stage++
		if stage <= 3 {
			return M{"action": "batch", "execution_step_id": "catalog", "calls": []M{{"tool_id": "core.application.capabilities", "arguments": M{"section": []string{"plugins", "sources", "workflows"}[stage-1]}}}, "finish": M{"action": "plan_next_batch", "instruction": "Plan remaining work from the returned section"}}
		}
		if bypass && stage == 4 {
			return M{"action": "answer", "answer": "Три раздела прочитаны.", "completion": M{"status": "blocked", "basis": "The previous instruction asked for a final answer"}}
		}
		if stage != wantStages || !boolean(input, "batch_verification_due") {
			t.Error("three continuations did not schedule a mandatory checkpoint", stage, input["batch_verification_due"])
		}
		return M{"action": "batch", "execution_step_id": "catalog", "calls": []M{}, "finish": M{"action": "verify", "achievements": []string{"All three catalog sections are read"}}}
	}, nil, nil, func(input M) any {
		if input["review_mode"] == "blocked" {
			t.Error("blocked answer reached completion review before the mandatory checkpoint")
		}
		return M{"valid": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай три раздела учебного каталога."}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 100)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || stage != wantStages {
		t.Fatal("checkpoint did not complete after the three data batches", row["status"], row["error"], stage)
	}
}

func TestChatScalarSavePointsToPatch(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Исправь кегль учебной таблицы", false)
	policyJob(t, s, func(q *request) {
		_, problem := q.chatStartTool(M{"tool_id": "core.chat_context.save", "arguments": M{"id": newID(), "revision": 1, "path": "/slides/0/blocks/0/font_size", "value": 18}}, M{"original": original}, M{}, M{}, nil, "synthetic_scalar", original, true)
		if !strings.Contains(problem, "core.chat_context.patch") || !strings.Contains(problem, "operations") {
			t.Fatal("scalar repair has no actionable patch contract", problem)
		}
	})
}

func TestPluginInspectionContractIsValidated(t *testing.T) {
	schema := toolObject(M{"content": M{"type": "object"}})
	base := []pluginTool{
		{ID: "inspect", Name: "Inspect", Instructions: "Inspect content", Version: 1, InputSchema: schema, OutputSchema: toolObject(M{"ok": M{"type": "boolean"}}, "ok"), Idempotent: true},
		{ID: "render", Name: "Render", Instructions: "Render inspected content", Version: 1, InputSchema: schema, OutputSchema: toolObject(M{}), Idempotent: true, RequiresInspection: &pluginToolInspection{ToolID: "inspect", DataFields: []string{"content"}}},
	}
	if !validPluginTools(base, nil, map[string]bool{pluginWorkflowExecute: true}, nil) {
		t.Fatal("valid generic inspection declaration rejected")
	}
	for _, variant := range []string{"missing", "writing", "wrong-output", "unknown-field", "duplicate-field", "cycle"} {
		var tools []pluginTool
		check(json.Unmarshal(workflowJSON(base), &tools))
		switch variant {
		case "missing":
			tools[1].RequiresInspection.ToolID = "absent"
		case "writing":
			tools[0].SideEffects = true
		case "wrong-output":
			tools[0].OutputSchema = toolObject(M{"ok": M{"type": "string"}})
		case "unknown-field":
			tools[1].RequiresInspection.DataFields = []string{"absent"}
		case "duplicate-field":
			tools[1].RequiresInspection.DataFields = []string{"content", "content"}
		case "cycle":
			tools[0].RequiresInspection = &pluginToolInspection{ToolID: "render", DataFields: []string{"content"}}
		}
		if validPluginTools(tools, nil, map[string]bool{pluginWorkflowExecute: true}, nil) {
			t.Error("invalid inspection declaration accepted", variant)
		}
	}
}

func TestOfficeInspectionDeclarationMatchesSchemas(t *testing.T) {
	raw := must(os.ReadFile("../../../plugins/office/tools.json"))
	var tools []pluginTool
	if err := json.Unmarshal(raw, &tools); err != nil || !validPluginTools(tools, nil, map[string]bool{pluginWorkflowExecute: true}, nil) {
		t.Fatal("bundled Office inspection declaration is invalid", err)
	}
	consumers := 0
	for _, tool := range tools {
		if tool.ID == "preview_pptx" || tool.ID == "create_pptx" {
			consumers++
			if tool.RequiresInspection == nil || tool.RequiresInspection.ToolID != "inspect_pptx" || len(tool.RequiresInspection.DataFields) != 4 {
				t.Fatal("Office rendering can bypass layout inspection", tool.ID)
			}
		}
	}
	if consumers != 2 {
		t.Fatal("Office renderer declarations missing")
	}
}
