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
	for _, pattern := range []string{`\.[Dd][Oo][Cc][Xx]$`, `^synthetic\.docx$`, `doc|sheet`, `^synthetic`, `docx`, `\$$`} {
		full := toolObject(M{"filename": M{"type": "string", "pattern": pattern}}, "filename")
		boundary := chatToolArgumentBoundary(full)
		generated := str(obj(obj(boundary, "properties"), "filename"), "pattern")
		if !strings.HasPrefix(generated, "^") || !strings.HasSuffix(generated, "$") {
			t.Fatal("generated pattern is not an explicit full match", generated)
		}
		// OpenAI strict decoding returns an empty answer when an anchor sits
		// inside a group followed by more pattern.
		if strings.Contains(strings.ReplaceAll(generated, `\$`, ""), "$)") {
			t.Fatal("anchor inside a group breaks hosted strict decoding", generated)
		}
		for _, name := range []string{"synthetic.docx", "directory\nsynthetic.DOCX", "a-sheet-file.txt", "bad.txt"} {
			value := M{"filename": name}
			if workflowValidateSchema(full, value) != workflowValidateSchema(boundary, value) {
				t.Fatal("generation changed pattern search semantics", pattern, name)
			}
		}
	}
}

// Hosted grammar compilers stop constraining an object whose anyOf carries
// only "required" fragments; the model then wrote another tool's arguments
// under this tool_id. The boundary must use complete object variants.
func TestChatToolBoundaryExpandsRequiredOnlyAlternatives(t *testing.T) {
	full := toolObject(M{"slides": M{"type": "array"}, "title": M{"type": "string"}, "context_id": M{"type": "string", "format": "uuid"}, "context_revision": M{"type": "integer", "minimum": 1}})
	full["anyOf"] = []M{{"required": []string{"slides"}}, {"required": []string{"context_id", "context_revision"}}}
	boundary := chatToolArgumentBoundary(full)
	variants := workflowRecords(boundary["anyOf"])
	if len(variants) != 2 {
		t.Fatal("alternatives were not expanded into object variants", boundary)
	}
	for _, variant := range variants {
		if variant["type"] != "object" || len(obj(variant, "properties")) != 4 || variant["additionalProperties"] != false || len(stringsArray(variant["required"])) == 0 {
			t.Fatal("variant is not a complete closed object", variant)
		}
	}
	id := "00000000-0000-4000-8000-000000000001"
	for _, value := range []M{
		{"slides": []any{}},
		{"context_id": id, "context_revision": 1, "title": "Учебный макет"},
		{"title": "Учебный макет", "summary": "s", "value": M{}, "validate_tool_id": "synthetic:create"},
		{"blocks": []any{}, "filename": "synthetic.docx"},
		{"context_id": id},
		{},
	} {
		if workflowValidateSchema(full, value) != workflowValidateSchema(boundary, value) {
			t.Fatal("expanded boundary changed which arguments are accepted", value)
		}
	}
}

func TestChatToolBoundaryMergesSingleRequiredFragment(t *testing.T) {
	full := toolObject(M{"context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}, "title": M{"type": "string"}}, "context_id")
	full["anyOf"] = []M{{"required": []string{"context_id", "context_revision"}}}
	boundary := chatToolArgumentBoundary(full)
	if boundary["anyOf"] != nil || len(stringsArray(boundary["required"])) != 2 {
		t.Fatal("a single required fragment must merge into the object", boundary)
	}
	if workflowValidateSchema(boundary, M{"context_id": "x"}) || !workflowValidateSchema(boundary, M{"context_id": "x", "context_revision": 1}) {
		t.Fatal("merged boundary lost the required pair", boundary)
	}
}

func TestChatToolBoundaryKeepsTypedAlternatives(t *testing.T) {
	full := M{"anyOf": []M{toolObject(M{"a": M{"type": "string"}}, "a"), toolObject(M{"b": M{"type": "integer"}}, "b")}}
	boundary := chatToolArgumentBoundary(full)
	if len(workflowRecords(boundary["anyOf"])) != 2 {
		t.Fatal("independent object alternatives must stay unchanged", boundary)
	}
}

func TestChatBatchReusesCompletedEffectInsteadOfRejectingRepeat(t *testing.T) {
	tool := M{"id": "synthetic:create", "side_effects": true}
	args := M{"filename": "synthetic.docx", "blocks": []any{"Учебный текст"}}
	run := "00000000-0000-4000-8000-000000000002"
	call := M{"tool_id": "synthetic:create", "arguments": args}
	completed := []M{{"tool_id": "synthetic:create", "arguments": args, "status": "COMPLETED", "run_id": run, "artifact": M{"file_id": "f"}}}
	ref := chatCompletedEffectResult(call, tool, completed)
	if ref["run_id"] != run || ref["reused"] != true || ref["status"] != "COMPLETED" {
		t.Fatal("completed identical effect was not reused", ref)
	}
	for _, prior := range []M{
		{"tool_id": "synthetic:create", "arguments": args, "status": "UNKNOWN", "run_id": run},
		{"tool_id": "synthetic:create", "arguments": args, "status": "FAILED", "run_id": run},
		{"tool_id": "synthetic:create", "arguments": M{"filename": "other.docx"}, "status": "COMPLETED", "run_id": run},
	} {
		if chatCompletedEffectResult(call, tool, []M{prior}) != nil {
			t.Fatal("only a completed identical effect may be reused", prior)
		}
	}
	if chatCompletedEffectResult(call, M{"id": "synthetic:create"}, completed) != nil {
		t.Fatal("read-only tools keep their own repeat rules")
	}
	// The latest identical attempt decides: an uncertain retry is not masked.
	if chatCompletedEffectResult(call, tool, append(completed, M{"tool_id": "synthetic:create", "arguments": args, "status": "UNKNOWN", "run_id": run})) != nil {
		t.Fatal("an uncertain later run must not be replaced by an older result")
	}
}
