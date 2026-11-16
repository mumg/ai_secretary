package server

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestGrammarReviewVerdictHasFailureOnlyIssues(t *testing.T) {
	raw := generationSchema("ChatCompletionReview", M{})
	before := append([]byte(nil), raw...)
	ordered := grammarPropertyOrder(raw)
	value, err := readGrammarOrdered(json.NewDecoder(bytes.NewReader(ordered)))
	if err != nil {
		t.Fatal(err)
	}
	branches, ok := value.(*orderedObject).values["anyOf"].([]any)
	if !ok || len(branches) != 2 {
		t.Fatal("review has no bounded verdict branches", string(ordered))
	}
	for _, branch := range branches {
		props := branch.(*orderedObject).values["properties"].(*orderedObject)
		if !reflect.DeepEqual(props.keys, []string{"valid", "issues"}) {
			t.Fatal("review still writes failure prose before choosing its verdict", props.keys)
		}
	}
	var schema any
	check(json.Unmarshal(ordered, &schema))
	compiler := jsonschema.NewCompiler()
	check(compiler.AddResource("https://test.invalid/review", schema))
	validator, err := compiler.Compile("https://test.invalid/review")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		json string
		ok   bool
	}{
		{`{"valid":true,"issues":[]}`, true},
		{`{"valid":false,"issues":["A required source is absent"]}`, true},
		{`{"valid":true,"issues":["The answer is correct after checking everything"]}`, false},
		{`{"valid":false,"issues":[]}`, false},
		{`{"valid":false,"issues":["` + strings.Repeat("x", 2001) + `"]}`, false},
	} {
		var reply any
		check(json.Unmarshal([]byte(tc.json), &reply))
		if (validator.Validate(reply) == nil) != tc.ok {
			t.Errorf("unexpected review grammar acceptance: %s", tc.json)
		}
	}
	if !bytes.Equal(raw, before) || !bytes.Equal(grammarPropertyOrder(ordered), ordered) {
		t.Fatal("review ordering changed the source contract or was not idempotent")
	}
	optional := []byte(`{"type":"object","properties":{"issues":{"type":"array"},"valid":{"type":"boolean"}}}`)
	if !bytes.Equal(grammarPropertyOrder(optional), optional) {
		t.Fatal("unrelated optional fields were treated as a review contract")
	}
}

func TestGrammarToolArgumentsKeepFiltersAfterScope(t *testing.T) {
	boundary := toolObject(M{"within": M{"type": "string"}, "aspect": M{"type": "string"}, "offset": M{"type": "integer", "minimum": 0}})
	call := toolObject(M{"tool_id": M{"const": "synthetic:objects", "type": "string"}, "arguments": boundary}, "tool_id", "arguments")
	ordered := grammarPropertyOrder(workflowJSON(call))
	value, err := readGrammarOrdered(json.NewDecoder(bytes.NewReader(ordered)))
	if err != nil {
		t.Fatal(err)
	}
	args := value.(*orderedObject).values["properties"].(*orderedObject).values["arguments"].(*orderedObject)
	allows := func(schema *orderedObject, fields []string) bool {
		props, ok := schema.values["properties"].(*orderedObject)
		if !ok {
			return false
		}
		cursor := 0
		for _, key := range props.keys {
			if cursor < len(fields) && key == fields[cursor] {
				cursor++
			}
		}
		return cursor == len(fields)
	}
	variants := []*orderedObject{args}
	if branches, ok := args.values["anyOf"].([]any); ok {
		variants = nil
		for _, branch := range branches {
			variants = append(variants, branch.(*orderedObject))
		}
	}
	for _, fields := range [][]string{{"within", "aspect"}, {"aspect", "within", "offset"}} {
		accepted := false
		for _, branch := range variants {
			accepted = accepted || allows(branch, fields)
		}
		if !accepted {
			t.Fatal("grammar closes a filter or page after writing a scope selector", fields)
		}
	}
	var schema M
	check(json.Unmarshal(ordered, &schema))
	for _, args := range []M{{"within": "DEMO", "aspect": "tech_stack"}, {"aspect": "tech_stack"}, {"offset": 50}, {}} {
		if !workflowValidateSchema(schema, M{"tool_id": "synthetic:objects", "arguments": args}) {
			t.Fatal("valid arguments lost", args)
		}
	}
	for _, args := range []M{{"offset": -1}, {"offset": "50"}, {"unknown": "x"}} {
		if workflowValidateSchema(schema, M{"tool_id": "synthetic:objects", "arguments": args}) {
			t.Fatal("argument validation weakened", args)
		}
	}
}

func TestGrammarFileHeaderDoesNotCloseTheDocumentBodyEarly(t *testing.T) {
	raw := json.RawMessage(`{"type":"object","properties":{"arguments":{"type":"object","properties":{"auto_layout":{"type":"boolean"},"destination":{"type":"string"},"edges":{"type":"array"},"filename":{"type":"string"},"layout_options":{"type":"object"},"nodes":{"type":"array"},"project_id":{"type":"string"},"title":{"type":"string"},"xml":{"type":"string"}}}}}`)
	ordered := string(grammarPropertyOrder(raw))
	previous := -1
	for _, name := range []string{"filename", "title", "destination", "project_id", "auto_layout", "layout_options", "nodes", "edges", "xml"} {
		position := strings.Index(ordered, `"`+name+`":`)
		if position <= previous {
			t.Fatalf("filename/title closed nodes and edges before document generation: %s", ordered)
		}
		previous = position
	}
}

// A grammar host writes fields in schema order; the tool ID must be chosen
// before its arguments, otherwise early-closed arguments select another tool.
func TestGrammarSchemaListsDiscriminatorsFirst(t *testing.T) {
	schema := M{"anyOf": []M{
		toolObject(M{"action": M{"type": "string", "const": "batch"}, "calls": M{"type": "array", "items": chatBatchCallSchema([]M{
			{"id": "core.chat_context.save", "input_schema": toolObject(M{"title": M{"type": "string"}, "value": M{"type": "object"}}, "value")},
			{"id": "core.review", "input_schema": M{"type": "object", "properties": M{"title": M{"type": "string"}}}},
		})}}, "action", "calls"),
	}}
	raw := workflowJSON(schema)
	ordered := grammarPropertyOrder(raw)
	var before, after any
	if json.Unmarshal(raw, &before) != nil || json.Unmarshal(ordered, &after) != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("reordering changed the schema:\n%s", ordered)
	}
	text := string(ordered)
	if !strings.Contains(text, `"properties":{"tool_id":{"const":"core.chat_context.save","type":"string"},"arguments"`) ||
		!strings.Contains(text, `"properties":{"action":{"const":"batch","type":"string"},"calls"`) {
		t.Fatalf("discriminators are not first: %s", text)
	}
	// A field literally named "properties" stays a schema, not a field map.
	nested := string(grammarPropertyOrder(json.RawMessage(`{"type":"object","properties":{"properties":{"type":"object","properties":{"z":{"type":"string"},"kind":{"const":"x"}}}}}`)))
	if !strings.Contains(nested, `"properties":{"kind":{"const":"x"},"z"`) {
		t.Fatalf("nested properties were not ordered: %s", nested)
	}
}
