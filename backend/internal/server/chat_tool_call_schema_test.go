package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestChatBatchSchemaPairsToolWithItsArguments(t *testing.T) {
	inspect := toolObject(M{"slides": M{"type": "array"}, "context_id": M{"type": "string", "format": "uuid"}, "context_revision": M{"type": "integer", "minimum": 1}})
	inspect["anyOf"] = []M{{"required": []string{"slides"}}, {"required": []string{"context_id", "context_revision"}}}
	tools := []M{
		{"id": "synthetic:inspect", "input_schema": inspect},
		{"id": "synthetic:read", "input_schema": toolObject(M{"file_id": M{"type": "string", "format": "uuid"}}, "file_id")},
	}
	for _, tool := range chatContextToolComponents() {
		if tool["id"] == "core.chat_context.save" {
			tools = append(tools, M{"id": tool["id"], "input_schema": tool["parameters_schema"]})
		}
	}
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "preview"}, "tools": tools}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	id := "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		id    string
		args  M
		valid bool
	}{
		{"synthetic:inspect", M{"file_id": id}, false},
		{"synthetic:read", M{"file_id": id}, true},
		{"synthetic:inspect", M{"context_id": id, "context_revision": 1}, true},
		{"synthetic:read", M{"context_id": id, "context_revision": 1}, false},
		{"core.chat_context.save", M{"slides": []M{}, "filename": "synthetic.pptx"}, false},
		{"core.chat_context.save", M{"title": "Учебный макет", "value": M{"slides": []M{}}}, true},
	} {
		batch := M{"action": "batch", "execution_step_id": "preview", "calls": []M{{"tool_id": tc.id, "arguments": tc.args}}, "finish": M{"action": "verify", "achievements": []string{"Requested synthetic result is available"}}}
		if workflowValidateSchema(schema, batch) != tc.valid {
			t.Error("model can mix one tool ID with another tool's arguments", tc.id, tc.args)
		}
	}
}

func TestChatToolArgumentBoundaryRemainsASuperset(t *testing.T) {
	full := toolObject(M{"body": toolObject(M{"text": M{"type": "string"}}, "text")}, "body")
	full["oneOf"] = []M{{"properties": M{"body": toolObject(M{"text": M{"const": "one"}}, "text")}}, {"properties": M{"body": toolObject(M{"text": M{"const": "two"}}, "text")}}}
	boundary := chatToolArgumentBoundary(full)
	for _, text := range []string{"one", "two"} {
		value := M{"body": M{"text": text}}
		if !workflowValidateSchema(full, value) || !workflowValidateSchema(boundary, value) {
			t.Fatal("boundary rejects a valid nested alternative", value, boundary)
		}
	}
	// Nested references are left to the exact dispatch validator; they must
	// not become a false closed object in the generation grammar.
	ref := M{"$ref": "#/$defs/payload"}
	if !workflowValidateSchema(chatToolArgumentBoundary(ref), M{"arbitrary": true}) {
		t.Fatal("unresolved root reference became a false restriction")
	}
}

func TestChatToolBoundaryDescribesArrayItems(t *testing.T) {
	full := toolObject(M{"slides": M{"type": "array", "minItems": 1, "maxItems": 100, "items": toolObject(M{"text": M{"type": "string"}}, "text")}}, "slides")
	boundary := chatToolArgumentBoundary(full)
	items, exists := obj(obj(boundary, "properties"), "slides")["items"]
	if !exists || items == nil {
		t.Fatal("array boundary must explicitly describe its generic items")
	}
	if !workflowValidateSchema(boundary, M{"slides": []M{{"text": "Учебный текст"}}}) {
		t.Fatal("generic array items reject valid nested data")
	}
}

func TestChatToolBoundaryAvoidsPatternLengthGrammarConflict(t *testing.T) {
	full := toolObject(M{"filename": M{"type": "string", "pattern": `\.[Pp][Pp][Tt][Xx]$`, "minLength": 6, "maxLength": 200}}, "filename")
	boundary := chatToolArgumentBoundary(full)
	field := obj(obj(boundary, "properties"), "filename")
	if field["pattern"] == nil || field["minLength"] != nil || field["maxLength"] != nil {
		t.Fatal("hosted grammar returns no choices for filename pattern combined with length bounds", field)
	}
	if !workflowValidateSchema(boundary, M{"filename": "sample.pptx"}) || workflowValidateSchema(boundary, M{"filename": "sample.docx"}) {
		t.Fatal("generation lost the filename format boundary")
	}
	if workflowValidateSchema(full, M{"filename": "a.pptx" + strings.Repeat("a", 201) + ".pptx"}) {
		t.Fatal("exact dispatch contract lost the length constraint")
	}
}

func TestChatToolBoundaryPreservesPatternSearchSemantics(t *testing.T) {
	for _, pattern := range []string{`\.[Dd][Oo][Cc][Xx]$`, `^synthetic\.docx$`, `doc|sheet`} {
		full := toolObject(M{"filename": M{"type": "string", "pattern": pattern}}, "filename")
		boundary := chatToolArgumentBoundary(full)
		generated := str(obj(obj(boundary, "properties"), "filename"), "pattern")
		if !strings.HasPrefix(generated, `^[\s\S]*(?:`) {
			t.Fatal("search pattern still compiles as an extension-only full match", generated)
		}
		for _, name := range []string{"synthetic.docx", "directory\nsynthetic.DOCX", "a-sheet-file.txt", "bad.txt"} {
			value := M{"filename": name}
			if workflowValidateSchema(full, value) != workflowValidateSchema(boundary, value) {
				t.Fatal("generation changed pattern search semantics", pattern, name)
			}
		}
	}
}
