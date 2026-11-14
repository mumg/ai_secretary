package server

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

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
