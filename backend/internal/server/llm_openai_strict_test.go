package server

import (
	"encoding/json"
	"slices"
	"testing"
)

// strictViolation reports the first construct OpenAI strict mode rejects.
func strictViolation(value any, path string) string {
	node, ok := openAIStrictMap(value)
	if !ok {
		return ""
	}
	if alternatives := workflowRecords(node["anyOf"]); len(alternatives) > 0 {
		for _, branch := range alternatives {
			if problem := strictViolation(branch, path+"/anyOf"); problem != "" {
				return problem
			}
		}
		return ""
	}
	if node["type"] == nil {
		return path + ": missing type"
	}
	for _, key := range []string{"oneOf", "allOf", "not", "uniqueItems", "minProperties", "maxProperties", "$ref"} {
		if node[key] != nil {
			return path + ": unsupported " + key
		}
	}
	if format := str(node, "format"); format != "" && !openAIStrictFormats[format] {
		return path + ": unsupported format " + format
	}
	types := openAIStrictTypes(node)
	if slices.Contains(types, "object") {
		fields := obj(node, "properties")
		if node["additionalProperties"] != false || len(fields) == 0 {
			return path + ": open object"
		}
		required := stringsArray(node["required"])
		for name, field := range fields {
			if !slices.Contains(required, name) {
				return path + ": optional property " + name
			}
			if problem := strictViolation(field, path+"/"+name); problem != "" {
				return problem
			}
		}
	}
	if slices.Contains(types, "array") {
		if node["items"] == nil {
			return path + ": array without items"
		}
		return strictViolation(node["items"], path+"/items")
	}
	return ""
}

func strictSchemaOf(t *testing.T, schema M) M {
	t.Helper()
	raw, ok := openAIStrictSchema(workflowJSON(schema))
	if !ok {
		t.Fatal("schema was not converted to strict mode", schema)
	}
	var strict M
	check(json.Unmarshal(raw, &strict))
	if problem := strictViolation(strict, "#"); problem != "" {
		t.Fatal("strict schema violates OpenAI rules:", problem, string(raw))
	}
	return strict
}

func TestOpenAIStrictSchemaClosesObjectsAndEncodesFreeForm(t *testing.T) {
	schema := toolObject(M{
		"action":  M{"const": "batch"},
		"title":   M{"type": "string", "maxLength": 200},
		"page":    M{"type": "integer", "minimum": 1},
		"value":   M{"type": "object"},
		"items":   M{"type": "array", "items": M{}},
		"link":    M{"type": "string", "format": "uri"},
		"options": M{"type": []string{"array", "string"}},
		"tags":    M{"type": "array", "uniqueItems": true, "items": M{"type": "string", "enum": []string{"a", "b"}}},
	}, "action", "value")
	strict := strictSchemaOf(t, schema)
	fields := obj(strict, "properties")
	if obj(fields, "action")["type"] != "string" {
		t.Fatal("const without type must get its literal type", fields["action"])
	}
	if !slices.Contains(openAIStrictTypes(obj(fields, "page")), "null") {
		t.Fatal("optional field must be nullable", fields["page"])
	}
	if obj(fields, "value")["type"] != "string" || str(obj(fields, "value"), "description") == "" {
		t.Fatal("free-form object must be a described JSON string", fields["value"])
	}
	if str(obj(obj(fields, "items"), "items"), "type") != "string" {
		t.Fatal("free-form array items must be JSON strings", fields["items"])
	}
	if obj(fields, "link")["format"] != nil {
		t.Fatal("unsupported string format must be removed", fields["link"])
	}
}

func TestOpenAIStrictDecoderRestoresOriginalContract(t *testing.T) {
	schema := toolObject(M{
		"action": M{"type": "string", "enum": []string{"batch", "answer"}},
		"value":  M{"type": "object"},
		"items":  M{"type": "array", "items": M{}},
		"note":   M{"type": "string"},
		"nested": toolObject(M{"page": M{"type": "integer"}, "path": M{"type": "string"}}, "path"),
	}, "action", "value")
	strictSchemaOf(t, schema)
	decoder, err := newOpenAIStrictDecoder(workflowJSON(schema))
	if err != nil {
		t.Fatal(err)
	}
	answer := M{"action": "batch", "value": `{"slides":[{"title":"Учебный слайд"}]}`, "items": []any{`{"a":1}`, `[1,2]`}, "note": nil, "nested": M{"page": nil, "path": "synthetic.txt"}}
	decoded, err := decoder.resolve(answer)
	if err != nil {
		t.Fatal(err)
	}
	if !workflowValidateSchema(schema, decoded) {
		t.Fatal("decoded answer violates the original schema", workflowSchemaProblem(schema, decoded), decoded)
	}
	if _, present := decoded["note"]; present {
		t.Fatal("null placeholder of an optional field must be removed", decoded)
	}
	if len(workflowRecords(obj(decoded, "value")["slides"])) != 1 {
		t.Fatal("JSON-encoded free-form value was not restored", decoded["value"])
	}
}

func TestOpenAIStrictAlternativesKeepExactFieldSets(t *testing.T) {
	// {"review"} or {"tool","arguments"}: an alternative limited by
	// maxProperties to its required fields must not admit the other fields.
	schema := toolObject(M{"review": M{"type": "string"}, "tool": M{"type": "string", "enum": []string{"read_file"}}, "arguments": toolObject(M{"path": M{"type": "string"}})})
	schema["oneOf"] = []M{{"required": []string{"review"}, "maxProperties": 1}, {"required": []string{"tool", "arguments"}, "maxProperties": 2}}
	wrapped, _ := openAIResponseSchema(workflowJSON(schema))
	var root M
	check(json.Unmarshal(wrapped, &root))
	strict := strictSchemaOf(t, root)
	variants := workflowRecords(obj(obj(strict, "properties"), "response")["anyOf"])
	if len(variants) != 2 {
		t.Fatal("oneOf alternatives were not expanded", strict)
	}
	for _, variant := range variants {
		fields := obj(variant, "properties")
		if _, review := fields["review"]; review && len(fields) != 1 {
			t.Fatal("review alternative admits tool fields", fields)
		}
	}
	decoder, err := newOpenAIStrictDecoder(workflowJSON(schema))
	if err != nil {
		t.Fatal(err)
	}
	decoded, _ := decoder.resolve(M{"tool": "read_file", "arguments": M{"path": nil}})
	if !workflowValidateSchema(schema, decoded) {
		t.Fatal("decoded alternative violates the original schema", decoded)
	}
	nullable := strictSchemaOf(t, toolObject(M{"graph": M{"anyOf": []M{{"type": "null"}, toolObject(M{"id": M{"type": "string"}}, "id")}}}, "graph"))
	for _, branch := range workflowRecords(obj(obj(nullable, "properties"), "graph")["anyOf"]) {
		if slices.Equal(openAIStrictTypes(branch), []string{"string", "null"}) {
			t.Fatal("a null alternative became a free-form JSON string", branch)
		}
	}
}

func TestOpenAIStrictCoversEveryDecisionSchema(t *testing.T) {
	tools := []M{
		{"id": "synthetic:create", "input_schema": toolObject(M{"filename": M{"type": "string", "pattern": `\.[Dd][Oo][Cc][Xx]$`, "maxLength": 200}, "blocks": M{"type": "array", "items": toolObject(M{"text": M{"type": "string"}}, "text")}}, "filename", "blocks")},
		{"id": "synthetic:list", "input_schema": M{"type": "object"}},
	}
	for _, tool := range chatContextToolComponents() {
		tools = append(tools, M{"id": tool["id"], "input_schema": tool["parameters_schema"]})
	}
	inputs := map[string]M{"ChatStepPlan": {"pipeline_phase": "execution", "execution_step": M{"id": "create"}, "tools": tools, "execution_plan": M{"cursor": 0}}}
	for name := range llmWireSchemas {
		if inputs[name] == nil {
			inputs[name] = M{}
		}
	}
	for name, input := range inputs {
		wrapped, _ := openAIResponseSchema(generationSchema(name, input))
		var root M
		check(json.Unmarshal(wrapped, &root))
		strictSchemaOf(t, root)
		if _, err := newOpenAIStrictDecoder(generationSchema(name, input)); err != nil {
			t.Fatal(name, err)
		}
	}
}

func TestOpenAIStrictOnlyForHostedOpenAI(t *testing.T) {
	for _, tc := range []struct {
		cfg    M
		strict bool
	}{
		{M{"provider": "openai", "base_url": "https://api.openai.com/v1"}, true},
		{M{"provider": "openai", "base_url": "https://gateway.example.test/openai/v1"}, false},
		{M{"provider": "openai_compatible", "base_url": "https://api.openai.com/v1"}, false},
	} {
		if openAIStrictHost(tc.cfg) != tc.strict {
			t.Fatal("unexpected strict selection", tc.cfg)
		}
	}
}
