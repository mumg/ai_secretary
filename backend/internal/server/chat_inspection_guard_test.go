package server

import (
	"encoding/json"
	"os"
	"slices"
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
	for _, tool := range tools {
		if tool.ID == "inspect_presentation" || tool.RequiresInspection != nil || tool.ContextPatchOutput != "" {
			t.Fatal("Office still exposes the old whole-layout inspection", tool.ID)
		}
		if tool.ID != "create_presentation" && tool.ID != "put_presentation_slide" {
			continue
		}
		properties := obj(tool.InputSchema, "properties")
		slide := obj(properties, "slide")
		if tool.ID == "create_presentation" {
			slide = obj(obj(properties, "slides"), "items")
		}
		block := obj(obj(obj(slide, "properties"), "blocks"), "items")
		for _, key := range []string{"type", "box"} {
			if !slices.Contains(stringsArray(block["required"]), key) {
				t.Fatalf("%s does not require %s at the block level", tool.ID, key)
			}
		}
	}
}
