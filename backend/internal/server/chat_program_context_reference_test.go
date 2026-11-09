package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestChatProgramPresentationMetadataGuidance(t *testing.T) {
	metadata := M{"saved_id": newID(), "revision": 1, "slides_count": 10}
	refs := M{
		"design_slides": M{"id": newID(), "revision": 1, "path": "/result/model_output/facts", "structure": chatProgramResultStructure(metadata)},
		"research":      M{"id": newID(), "revision": 1, "path": "/result/model_output/facts", "structure": chatProgramResultStructure(M{"quick_start_read": true})},
	}
	for _, files := range [][]M{nil, {{"id": newID(), "filename": "synthetic.pptx", "media_type": "application/vnd.openxmlformats-officedocument.presentationml.presentation"}}} {
		var schema M
		check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "artifacts": refs, "files": files}), &schema))
		description := ""
		for _, branch := range workflowRecords(schema["anyOf"]) {
			properties := obj(branch, "properties")
			if str(obj(properties, "action"), "const") == "program" {
				description = str(obj(properties, "program"), "description")
			}
		}
		parts := []string{"path", "structure", "ref.value===undefined", "context_patch"}
		if len(files) == 0 {
			parts = append(parts, "context_id:meta.saved_id", "context_revision:meta.revision", `input.artifacts["design_slides"].value`)
		}
		for _, part := range parts {
			if !strings.Contains(description, part) {
				t.Fatal("missing reference or metadata guidance", part)
			}
		}
		for _, misleading := range []string{"Данные для скрипта уже загружены", "Для нового документа сначала создай файл", "ref.nodes/ref.artifacts"} {
			if strings.Contains(description, misleading) {
				t.Fatal("schema still promises a materialized layout or forces export", misleading)
			}
		}
		if len(files) > 0 && !strings.Contains(description, "file.id в file_id") {
			t.Fatal("saved file guidance was lost")
		}
		if len(files) > 0 && strings.Contains(description, "Пример аргументов из метаданных") {
			t.Fatal("metadata example displaced the real file input")
		}
	}
}

func TestChatProgramPresentationMetadataResolvesForPlugin(t *testing.T) {
	s, plugin, session, turn := previewFixture(t)
	value := previewSpec()
	slides := workflowRecords(value["slides"])
	slides[0]["notes"] = "SYNTHETIC_PRIVATE_SLIDE_BODY"
	value["slides"] = slides
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
	policyJob(t, s, func(q *request) {
		output := M{"model_output": M{"facts": M{"saved_id": saved["id"], "revision": saved["revision"], "slides_count": 2}}}
		outer := q.chatProgramStoreArtifact(turn, "", "Synthetic step result", M{"result": output})
		agent := M{}
		q.chatProgramBindStepResult(agent, M{"execution_step_id": "design_slides"}, outer, output, turn)
		input := M{"artifacts": chatProgramInputArtifacts(agent)}
		code := `const meta=input.artifacts.design_slides.value;
assert(meta && meta.saved_id && !meta.slides,"Step exposes metadata, not slides");
return {context_id:meta.saved_id,context_revision:meta.revision,page:1,
context_patch:[{op:"replace",path:"/slides/0/title",value:"Уточнённый учебный слайд"}]};`
		out, err := chatProgramRun(context.Background(), code, q.chatProgramMaterializedInput(input, turn), M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
		if err != nil || out["kind"] != "done" {
			t.Fatal("metadata cannot be used as a plugin context reference", err)
		}
		args := obj(out, "value")
		if args["context_id"] != saved["id"] || args["context_id"] == outer["id"] || args["slides"] != nil || strings.Contains(string(workflowJSON(input)), "SYNTHETIC_PRIVATE_SLIDE_BODY") {
			t.Fatal("layout body leaked or result ID was used instead of saved layout ID")
		}
		var component M
		for _, item := range q.workflowCatalog() {
			if item["id"] == str(plugin, "id")+":preview" {
				component = item
				break
			}
		}
		if component == nil {
			t.Fatal("preview component unavailable")
		}
		resolved, ref, mutation := q.chatContextPluginParameters(component, args, M{"original": turn}, M{"object_type": "chat", "mode": "live"})
		if problem := workflowSchemaProblem(obj(component, "parameters_schema"), resolved); problem != "" {
			t.Fatal("resolved layout does not match the actual plugin", problem)
		}
		pages := workflowRecords(resolved["slides"])
		if len(pages) != 2 || pages[0]["notes"] != "SYNTHETIC_PRIVATE_SLIDE_BODY" || pages[0]["title"] != "Уточнённый учебный слайд" || num(resolved, "page") != 1 || ref["id"] != saved["id"] || mutation == nil {
			t.Fatal("host did not resolve the saved layout and targeted patch")
		}
		if hash(obj(q.chatContextRecord(str(saved, "id"), session, false), "value")) != hash(value) {
			t.Fatal("uncommitted patch changed the saved layout")
		}
	})
}
