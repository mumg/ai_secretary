package server

import (
	"encoding/json"
	"os"
	"testing"
)

func drawioPreviewToolFixture(t *testing.T) M {
	t.Helper()
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/drawio/tools.json")), &tools))
	for _, tool := range tools {
		if tool["id"] == "preview_drawio" {
			tool["id"] = "drawio:preview_drawio"
			return tool
		}
	}
	t.Fatal("drawio preview contract not found")
	return nil
}

func TestChatDrawioPreviewGenerationPreservesPageUnion(t *testing.T) {
	tool := drawioPreviewToolFixture(t)
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "show_result"}, "tools": []M{tool}}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	var wire M
	check(json.Unmarshal(grammarPropertyOrder(ollamaGrammarSchema(workflowJSON(schema))), &wire))
	for _, tc := range []struct {
		name  string
		page  any
		valid bool
	}{
		{"first-page", 0, true},
		{"last-page", 19, true},
		{"all-pages", "all", true},
		{"object", M{"index": 0}, false},
		{"reported-schema-fragment", M{"const": "all"}, false},
		{"schema-as-value", M{"type": "integer", "value": 0}, false},
		{"negative", -1, false},
		{"too-large", 20, false},
		{"arbitrary-string", "first", false},
		{"null", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := M{"file_id": "00000000-0000-4000-8000-000000000011", "page": tc.page}
			decision := M{"action": "batch", "execution_step_id": "show_result", "calls": []M{{"tool_id": tool["id"], "arguments": args}}, "finish": M{"action": "verify", "achievements": []string{"Диаграмма показана в чате"}}}
			for _, stage := range []M{schema, wire} {
				if workflowValidateSchema(stage, decision) != tc.valid {
					t.Fatalf("page=%v: generation/transport must match scalar page union (want valid=%v)", tc.page, tc.valid)
				}
			}
		})
	}
}

func TestChatToolFieldUnionsStayShallowAndGrammarCompatible(t *testing.T) {
	page := obj(obj(obj(drawioPreviewToolFixture(t), "input_schema"), "properties"), "page")
	boundary := chatToolFieldBoundary(page)
	if boundary["allOf"] != nil || len(workflowRecords(boundary["anyOf"])) != 2 {
		t.Fatal("scalar union wrapped in allOf is ignored by compatible grammar hosts", boundary)
	}
	for _, keyword := range []string{"anyOf", "oneOf", "allOf"} {
		full := M{keyword: []M{{"type": "string", "enum": []string{"all"}}, {"type": "integer", "minimum": 0, "maximum": 19}}}
		exact := toolObject(M{"value": full}, "value")
		boundary := toolObject(M{"value": chatToolFieldBoundary(full)}, "value")
		for _, value := range []any{"all", 0, 19, 20, -1, M{"const": "all"}, nil} {
			if workflowValidateSchema(exact, M{"value": value}) != workflowValidateSchema(boundary, M{"value": value}) {
				t.Fatalf("%s scalar constraints changed for %v", keyword, value)
			}
		}
	}
	full := M{"oneOf": []M{toolObject(M{"text": M{"const": "one"}}, "text"), toolObject(M{"text": M{"const": "two"}}, "text")}}
	shallow := chatToolFieldBoundary(full)
	for _, text := range []string{"one", "two"} {
		if !workflowValidateSchema(shallow, M{"text": text}) {
			t.Fatal("relaxed nested alternatives reject valid document data")
		}
	}
	for _, branch := range workflowRecords(shallow["anyOf"]) {
		if branch["properties"] != nil {
			t.Fatal("nested document bodies duplicated in the boundary")
		}
	}
}
