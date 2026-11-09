package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProgramLargePreviewContractSurvivesBudget(t *testing.T) {
	preview := M{"id": "synthetic:preview_pptx", "name": "Показать презентацию PowerPoint", "description": "Предпросмотр всех слайдов презентации", "preview_format": "pages", "instructions": strings.Repeat("Synthetic layout schema field. ", 6000)}
	other := M{"id": "synthetic:preview_diagram", "name": "Показать схему", "preview_format": "pages", "instructions": strings.Repeat("Synthetic unrelated schema. ", 6000)}
	catalog := []M{other, preview}
	loaded := chatProgramStepTools(catalog, []M{other}, M{"title": "Показать презентацию PowerPoint", "expected_result": "Все слайды презентации показаны"}, M{}, "Покажи всю презентацию preview_pptx")
	if loaded[0]["id"] != preview["id"] || llmTokenSize(preview) <= 6000 {
		t.Fatal("fixture did not select an oversized primary contract")
	}
	available := chatAvailableTools(catalog, loaded, 16384)
	if chatProgramTool(available, str(preview, "id")) == nil {
		t.Fatal("correct renderer displaced by a smaller contract", available)
	}
	wire := syntheticChatProgram()
	wire["program"] = `const result=await tools.call("synthetic:preview_pptx",{}, {step_id:"show"});return result;`
	wire["declarations"] = []M{{"step_id": "show", "tool_id": preview["id"], "side_effects": true, "expected_result": "Rendered pages", "max_calls": 1, "require_review": false}}
	schema := generationSchema("ChatProgramPlan", M{"tools": available, "pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState()})
	var definition M
	check(json.Unmarshal(schema, &definition))
	wire["execution_step_id"] = "synthetic_batch"
	if problem := workflowSchemaProblem(definition, wire); problem != "" {
		t.Fatal("renderer missing from declaration enum", problem)
	}
}

func TestProgramLiteralTargetMustMatchDeclaration(t *testing.T) {
	p := syntheticChatProgram()
	p["program"] = `const result=await tools.call("synthetic:preview_pptx",{}, {step_id:"show"});return result;`
	p["declarations"] = []M{{"step_id": "show", "tool_id": "synthetic:preview_diagram", "side_effects": true, "max_calls": 1}}
	if problem := chatProgramBindingProblem(p); !strings.Contains(problem, "synthetic:preview_pptx") || !strings.Contains(problem, "synthetic:preview_diagram") {
		t.Fatal("literal/declaration mismatch accepted", problem)
	}
	p["declarations"] = []M{{"step_id": "show", "tool_id": "synthetic:preview_pptx"}}
	if problem := chatProgramBindingProblem(p); problem != "" {
		t.Fatal("matching target rejected", problem)
	}
	p["declarations"] = []M{{"step_id": "show", "tool_id": "", "tool_query": "synthetic presentation preview"}}
	if problem := chatProgramBindingProblem(p); problem != "" {
		t.Fatal("dynamic receipt check moved into static validation", problem)
	}
}

func TestProgramFileMutationsNeedActualInput(t *testing.T) {
	saved := M{"type": "object", "properties": M{"status": M{"const": "saved"}}}
	create := M{"id": "synthetic:create", "input_schema": toolObject(M{"xml": M{"type": "string"}}, "xml"), "output_schema": saved}
	edit := M{"id": "synthetic:edit", "input_schema": toolObject(M{"file_id": M{"type": "string"}}, "file_id"), "output_schema": saved}
	preview := M{"id": "synthetic:preview", "preview_format": "png", "input_schema": toolObject(M{"file_id": M{"type": "string"}}, "file_id"), "output_schema": M{"type": "object", "properties": M{"status": M{"const": "rendered"}}}}
	tools := chatProgramFileTools([]M{create, edit, preview}, nil)
	if chatProgramTool(tools, "synthetic:edit") != nil || chatProgramTool(tools, "synthetic:create") == nil || chatProgramTool(tools, "synthetic:preview") == nil {
		t.Fatal("new file path requires an existing file", tools)
	}
	if chatProgramTool(chatProgramFileTools([]M{create, edit, preview}, []M{{"id": newID()}}), "synthetic:edit") == nil {
		t.Fatal("existing file cannot be edited")
	}
}
func TestProgramLayoutPreviewDoesNotSelectFileOnlyReader(t *testing.T) {
	reader := M{"id": "synthetic:read_pptx", "input_schema": toolObject(M{"file_id": M{"type": "string"}}, "file_id"), "side_effects": false}
	preview := M{"id": "synthetic:preview_pptx", "input_schema": toolObject(M{"context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}}, "context_id", "context_revision"), "preview_format": "pages", "side_effects": true}
	catalog := []M{reader, preview}
	tools := chatProgramFileTools(catalog, nil)
	if chatProgramTool(tools, str(reader, "id")) != nil || chatProgramTool(tools, str(preview, "id")) == nil {
		t.Fatal("layout-only planning offers a file reader instead of preview", tools)
	}
	if chatProgramTool(chatProgramFileTools(catalog, []M{{"id": newID()}}), str(reader, "id")) == nil {
		t.Fatal("reader unavailable for an actual file")
	}
	summary := toolCatalogSummary([]M{preview})
	if str(summary[0], "preview_format") != "pages" {
		t.Fatal("tool summary dropped preview capability")
	}
}

func TestProgramMemoryIdDoesNotBecomeFileInput(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная схема", false)
	policyJob(t, s, func(q *request) {
		ref := q.chatProgramStoreArtifact(original, "", "Synthetic memory", M{"xml": "<mxfile/>"})
		agent := M{}
		q.chatProgramRememberFile(agent, M{"id": ref["id"], "status": "saved", "media_type": "application/vnd.jgraph.mxfile", "filename": "example.drawio"})
		if len(chatProgramFileInputs(agent, original)) != 0 {
			t.Fatal("working-memory ID accepted as a file")
		}
	})
}
