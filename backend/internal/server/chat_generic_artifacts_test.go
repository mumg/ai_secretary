package server

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenericPreviewAcceptsOpaqueSources(t *testing.T) {
	for _, source := range []string{"graph TD\nA[Учебный этап] --> B[Проверка]", "@startuml\nactor Example\nExample -> Service : Check\n@enduml"} {
		s := testServer(t)
		s.Config.DataDir = t.TempDir()
		raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(manifest M) {
			manifest["file_transport"], manifest["permissions"] = "binary", []string{pluginWorkflowExecute}
			manifest["tools"] = []pluginTool{{ID: "render", Name: "Synthetic opaque renderer", Instructions: "Render the supplied source", Version: 1, InputSchema: toolObject(M{"source": M{"type": "string"}}, "source"), OutputSchema: toolObject(M{"width": M{"type": "integer"}, "height": M{"type": "integer"}}, "width", "height"), SideEffects: true, Idempotent: true, PreviewFormat: "pages"}}
		})
		plugin := uploadSourcePluginPackage(t, s, raw, 201)
		turn := chatContextFixture(t, s, "", "Покажи учебную схему.", false)
		run := previewRun(t, s, turn, str(plugin, "id")+":render", M{"source": source})
		step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
		parameters := obj(step, "parameters")
		if parameters["source"] != source || parameters["slides"] != nil || parameters["filename"] != nil {
			t.Fatal("The host reinterpreted opaque source as an Office layout", parameters)
		}
		png := previewPNG("Opaque renderer transport fixture")
		body := M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "pages", "pages": []M{{"key": "diagram", "position": 0, "title": "Учебная схема", "notes": "", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(png)}}}}
		ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 422)
		policyJob(t, s, func(q *request) {
			if num(q.one("SELECT count(*) n FROM chat_previews WHERE session_id=$1", turn["session_id"]), "n") != 0 {
				t.Fatal("Invalid renderer metadata persisted an artifact")
			}
		})
		body["result"] = M{"width": 16, "height": 9}
		ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 200)
		preview := previewGet(t, s, str(turn, "session_id"))
		next := chatContextFixture(t, s, str(turn, "session_id"), "Покажи исходник схемы", false)
		policyJob(t, s, func(q *request) {
			page := q.chatReadPreviewSource(next, M{"preview_id": preview["id"]})
			if str(page, "text") != string(workflowJSON(M{"source": source})) {
				t.Fatal("Opaque diagram source was lost or reconstructed", page)
			}
		})
		pages := workflowRecords(preview["pages"])
		if len(pages) != 1 || pages[0]["page_key"] != "diagram" || num(pages[0], "position") != 0 {
			t.Fatal("Generic raster result was not published", preview, run)
		}
	}
}

func TestChatContextOverviewIndexesAnyJSONCollection(t *testing.T) {
	for _, collection := range []string{"diagrams", "frames", "nodes/list", "sections"} {
		fileID := newID()
		value := M{collection: []M{{"id": "alpha", "name": "Учебный пример", "source": "graph TD\nA --> B", "asset": M{"file_id": fileID, "media_type": "image/png", "alt": "Нейтральная картинка"}}, {"id": "beta", "text": "Второй элемент"}}}
		before := hash(value)
		overview := chatContextOverview(value, 0, 1)
		pages := workflowRecords(overview["pages"])
		path := "/" + strings.ReplaceAll(collection, "/", "~1")
		if overview["primary_collection"] != path || num(overview, "pages_count") != 2 || num(overview, "next_page_offset") != 1 || len(pages) != 1 || pages[0]["path"] != path+"/0" || pages[0]["title"] != "Учебный пример" || len(workflowRecords(pages[0]["images"])) != 1 || hash(value) != before {
			t.Fatal("Collection index depends on one document format", overview)
		}
	}
	code := "@startuml\nactor Example\n@enduml"
	overview := chatContextOverview(M{"source": code})
	fields := workflowRecords(overview["fields"])
	if len(fields) != 1 || fields[0]["path"] != "/source" || fields[0]["excerpt"] != code || overview["pages_count"] != nil {
		t.Fatal("Plain source requires invented slides", overview)
	}
}

func TestSkillOptionalProviderDoesNotBlockOtherFormats(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	raw := skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("generic-artifact-style"), "secretary.json": []byte(`{"tools":[{"package_id":"absent_renderer","tool_id":"export","optional":true}]}`)})
	installSkill(t, s, raw, "", 201)
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("generic-artifact-style")
		dependencies := obj(loaded, "dependencies")
		if !boolean(dependencies, "available") || len(workflowRecords(dependencies["missing_tools"])) != 0 || len(workflowRecords(dependencies["missing_optional_tools"])) != 1 {
			t.Fatal("One unavailable optional provider blocked the whole method", dependencies)
		}
	})
}

func TestGenericContextPatchFeedsOpaqueRenderer(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	props := M{"source": M{"type": "string"}, "scale": M{"type": "integer", "x-context-override": true}, "context_id": M{"type": "string", "format": "uuid"}, "context_revision": M{"type": "integer"}}
	schema := toolObject(props)
	schema["anyOf"] = []M{{"required": []string{"source"}}, {"required": []string{"context_id", "context_revision"}}}
	raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(manifest M) {
		manifest["file_transport"], manifest["permissions"] = "binary", []string{pluginWorkflowExecute}
		manifest["tools"] = []pluginTool{{ID: "render", Name: "Opaque renderer", Instructions: "Render the source", Version: 1, InputSchema: schema, OutputSchema: M{"type": "object"}, SideEffects: true, Idempotent: true, PreviewFormat: "pages"}}
	})
	plugin := uploadSourcePluginPackage(t, s, raw, 201)
	turn := chatContextFixture(t, s, "", "Обнови учебную схему и покажи результат.", false)
	saved := contextSave(t, s, turn, M{"title": "Учебная схема", "value": M{"source": "graph TD\nA --> B", "scale": 1}})
	badRun := previewRun(t, s, turn, str(plugin, "id")+":render", M{"context_id": saved["id"], "context_revision": 1, "source": "Unexpected replacement"})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", badRun)["state"] != "FAILED" || num(q.chatContextRecord(str(saved, "id"), str(turn, "session_id"), false), "revision") != 1 {
			t.Fatal("Unannounced content override changed working data")
		}
	})
	source := "graph TD\nA --> B\nB --> C"
	run := previewRun(t, s, turn, str(plugin, "id")+":render", M{"context_id": saved["id"], "context_revision": 1, "scale": 2, "context_patch": []M{{"op": "replace", "path": "/source", "value": source}}})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	if obj(step, "parameters")["source"] != source || obj(step, "parameters")["slides"] != nil || num(obj(step, "parameters"), "scale") != 2 {
		t.Fatal("Compound dispatch imposed a document model", step)
	}
	policyJob(t, s, func(q *request) {
		actual := q.chatContextRecord(str(saved, "id"), str(turn, "session_id"), false)
		op := obj(q.wfOne("SELECT operation FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2", run, str(plugin, "id")+":render"), "operation")
		if num(actual, "revision") != 2 || obj(actual, "value")["source"] != source || num(obj(op, "context_ref"), "revision") != 2 || op["preview_format"] != "pages" {
			t.Fatal("Generic state and renderer version diverged", actual, op)
		}
	})
	body := M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "pages", "pages": []M{{"key": "diagram", "position": 0, "title": "Учебная схема", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(previewPNG("Generic transport fixture"))}}}}
	for _, invalid := range []M{{"position": "0"}, {"position": 1.5}, {"position": -1}, {"key": "../invalid"}} {
		bad := workflowClone(body)
		pages := workflowRecords(obj(bad, "preview_output")["pages"])
		page := pages[0]
		for key, value := range invalid {
			page[key] = value
		}
		obj(bad, "preview_output")["pages"] = pages
		ragReaderInvoke(t, s, plugin, "workflow:component-complete", bad, 422)
	}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 200)
	previewGet(t, s, str(turn, "session_id"))
}
