package server

import "testing"

func TestUndeclaredInspectionIsNotInventedForPlugin(t *testing.T) {
	s, plugin, _, turn := previewFixture(t)
	policyJob(t, s, func(q *request) {
		catalog := q.toolCatalog()
		preview := chatCatalogTool(catalog, str(plugin, "id")+":preview")
		if preview["inspection_required"] != false || len(obj(preview, "requires_inspection")) != 0 {
			t.Fatal("plugin without an inspection declaration acquired a requirement", preview)
		}
		if tools := chatInspectionTools(catalog, []M{preview}); len(tools) != 1 {
			t.Fatal("an undeclared inspector was discovered")
		}
	})
	run := previewRun(t, s, turn, str(plugin, "id")+":preview", previewSpec())
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, run)["state"] != "WAITING" {
			t.Fatal("rendering was blocked by an invented inspection")
		}
	})
}

func TestInspectionAutomaticPatchIsSavedAndAuthorizesItsActualRevision(t *testing.T) {
	s, plugin, session, turn := inspectionFixture(t)
	declareSyntheticNormalization(t, s, plugin)
	value := previewSpec()
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
	run := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	patch := []M{{"op": "replace", "path": "/theme/font", "value": "Normalized Synthetic Font"}}
	value["theme"] = M{"font": "Normalized Synthetic Font"}
	completion := M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": true, "automatic_patch": patch, "presentation": value, "automatic_adjustments": []M{{"path": "/theme/font", "to": "Normalized Synthetic Font"}}}}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", completion, 200)
	policyJob(t, s, func(q *request) {
		stored := q.chatContextRecord(str(saved, "id"), session, false)
		result := obj(q.wfOne(`SELECT output#>'{context,tool_result}' result FROM wf_runs WHERE id=$1`, run), "result")
		if num(stored, "revision") != 2 || hash(stored["value"]) != hash(value) || num(obj(result, "context_ref"), "revision") != 2 {
			t.Fatal("automatic inspection changes were not committed and exposed", result, stored["revision"])
		}
	})
	// Transport retries must not create another saved revision.
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", completion, 200)
	policyJob(t, s, func(q *request) {
		if num(q.chatContextRecord(str(saved, "id"), session, false), "revision") != 2 {
			t.Fatal("completion retry reapplied automatic changes")
		}
	})
	render := previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 2})
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, render)["state"] != "WAITING" {
			t.Fatal("normalized inspection did not authorize its saved content")
		}
	})
}

func declareSyntheticNormalization(t *testing.T, s *Server, plugin M) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		manifest := obj(q.one(`SELECT package_manifest FROM plugin_installations WHERE id=$1`, plugin["id"]), "package_manifest")
		tools := workflowRecords(manifest["tools"])
		tools[2]["context_patch_output"] = "automatic_patch"
		tools[2]["output_schema"] = toolObject(M{"ok": M{"type": "boolean"}, "automatic_patch": chatContextPatchSchema(), "presentation": M{"type": "object"}, "automatic_adjustments": M{"type": "array"}}, "ok", "automatic_patch")
		manifest["tools"] = tools
		q.exec(`UPDATE plugin_installations SET package_manifest=$2 WHERE id=$1`, plugin["id"], workflowJSON(manifest))
	})
}

func TestInspectionConcurrentNormalizationDoesNotOverwriteEdits(t *testing.T) {
	for _, edit := range []bool{false, true} {
		t.Run(map[bool]string{false: "identical", true: "concurrent_edit"}[edit], func(t *testing.T) {
			s, plugin, session, turn := inspectionFixture(t)
			declareSyntheticNormalization(t, s, plugin)
			value := previewSpec()
			saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
			run := previewRun(t, s, turn, str(plugin, "id")+":inspect", M{"context_id": saved["id"], "context_revision": 1})
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			value["theme"] = M{"font": "Normalized Synthetic Font"}
			if edit {
				value["title"] = "Изменённый учебный макет"
			}
			contextSave(t, s, turn, M{"id": saved["id"], "revision": 1, "value": value})
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"ok": true, "automatic_patch": []M{{"op": "replace", "path": "/theme/font", "value": "Normalized Synthetic Font"}}}}, 200)
			policyJob(t, s, func(q *request) {
				stored := q.chatContextRecord(str(saved, "id"), session, false)
				if num(stored, "revision") != 2 || hash(stored["value"]) != hash(value) {
					t.Fatal("inspection overwrote concurrent data", stored)
				}
				state := str(q.wfOne(`SELECT state FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2`, run, str(plugin, "id")+":inspect"), "state")
				if edit && state != "FAILED" || !edit && state != "COMPLETED" {
					t.Fatal("stale normalization was not resolved definitively", state)
				}
			})
		})
	}
}
