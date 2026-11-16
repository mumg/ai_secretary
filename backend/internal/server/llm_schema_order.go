package server

import (
	"bytes"
	"encoding/json"
	"sort"
)

// Grammar-constrained hosts (llama.cpp, Ollama, vLLM) generate object fields
// in the order the schema lists them, and Go marshals map keys
// alphabetically. A batch call variant then starts with "arguments" and only
// afterwards picks "tool_id" from the variants the written arguments still
// fit: arguments meant for core.chat_context.save that were closed early
// matched only core.review and were sent under its ID. Discriminator fields
// (a property with a const or a single enum value) are therefore listed
// first in every properties object, so the model commits to the tool, action
// or variant before writing its content. Document identity/metadata precede
// bodies: alphabetical edges/nodes before filename/title forced a model that
// started with the header into the remaining XML field instead of nodes.
// Small scalar tool argument objects expose alternative optional-field starts:
// writing a scope selector must not close an earlier optional filter. Validation
// semantics are unchanged; large document bodies keep their authored ordering.
func grammarPropertyOrder(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := readGrammarOrdered(decoder)
	if err != nil {
		return raw
	}
	value = grammarReviewVerdicts(value)
	var out bytes.Buffer
	if writeGrammarOrdered(&out, value, false) != nil {
		return raw
	}
	return out.Bytes()
}

// A review must choose its verdict before filling the failure-only field.
// Alphabetical issues -> valid otherwise encourages scratch reasoning in issues
// before the model has selected the verdict. These grammar branches prevent a
// successful verdict from carrying alleged errors; neither branch presumes that
// the reviewed answer is correct. The persisted validation schema stays intact.
func grammarReviewVerdicts(value any) any {
	root, ok := value.(*orderedObject)
	if !ok {
		return value
	}
	props, ok := root.values["properties"].(*orderedObject)
	if !ok || len(props.keys) != 2 {
		return value
	}
	valid, validOK := props.values["valid"].(*orderedObject)
	issues, issuesOK := props.values["issues"].(*orderedObject)
	if !validOK || !issuesOK || valid.values["type"] != "boolean" || issues.values["type"] != "array" {
		return value
	}
	required := map[string]bool{}
	names, _ := root.values["required"].([]any)
	for _, field := range names {
		if name, ok := field.(string); ok {
			required[name] = true
		}
	}
	if !required["valid"] || !required["issues"] {
		return value
	}
	branches := []any{}
	for _, verdict := range []bool{true, false} {
		fields := map[string]any{}
		for key, field := range root.values {
			fields[key] = field
		}
		issueValues := map[string]any{}
		for key, field := range issues.values {
			issueValues[key] = field
		}
		issueKeys := append([]string(nil), issues.keys...)
		if verdict {
			delete(issueValues, "minItems")
			issueKeys = nil
			for _, key := range issues.keys {
				if key != "minItems" {
					issueKeys = append(issueKeys, key)
				}
			}
			if _, exists := issueValues["maxItems"]; !exists {
				issueKeys = append(issueKeys, "maxItems")
			}
			issueValues["maxItems"] = json.Number("0")
		} else {
			if _, exists := issueValues["minItems"]; !exists {
				issueKeys = append(issueKeys, "minItems")
			}
			issueValues["minItems"] = json.Number("1")
		}
		fields["properties"] = &orderedObject{keys: []string{"valid", "issues"}, values: map[string]any{
			"valid":  &orderedObject{keys: []string{"const"}, values: map[string]any{"const": verdict}},
			"issues": &orderedObject{keys: issueKeys, values: issueValues},
		}}
		branches = append(branches, &orderedObject{keys: root.keys, values: fields})
	}
	return &orderedObject{keys: []string{"anyOf"}, values: map[string]any{"anyOf": branches}}
}

// orderedObject keeps the authored key order of a JSON object.
type orderedObject struct {
	keys   []string
	values map[string]any
}

func readGrammarOrdered(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch delim := token.(type) {
	case json.Delim:
		if delim == '{' {
			object := &orderedObject{values: map[string]any{}}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				name, _ := key.(string)
				value, err := readGrammarOrdered(decoder)
				if err != nil {
					return nil, err
				}
				if _, seen := object.values[name]; !seen {
					object.keys = append(object.keys, name)
				}
				object.values[name] = value
			}
			_, err = decoder.Token()
			return object, err
		}
		items := []any{}
		for decoder.More() {
			item, err := readGrammarOrdered(decoder)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		_, err = decoder.Token()
		return items, err
	}
	return token, nil
}

func grammarDiscriminator(schema any) bool {
	object, ok := schema.(*orderedObject)
	if !ok {
		return false
	}
	if _, present := object.values["const"]; present {
		return true
	}
	values, ok := object.values["enum"].([]any)
	return ok && len(values) == 1
}

func writeGrammarOrdered(out *bytes.Buffer, value any, properties bool) error {
	switch x := value.(type) {
	case *orderedObject:
		keys := append([]string(nil), x.keys...)
		if properties {
			sort.SliceStable(keys, func(i, j int) bool {
				a, b := grammarDiscriminator(x.values[keys[i]]), grammarDiscriminator(x.values[keys[j]])
				if a != b {
					return a
				}
				if _, file := x.values["filename"]; file {
					return grammarDocumentFieldRank(keys[i]) < grammarDocumentFieldRank(keys[j])
				}
				return false
			})
		}
		out.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := writeGrammarScalar(out, key); err != nil {
				return err
			}
			out.WriteByte(':')
			// Only a schema's "properties" map holds field names; a
			// property literally called "properties" is a schema again.
			child := x.values[key]
			if properties && key == "arguments" && grammarDiscriminator(x.values["tool_id"]) {
				child = grammarToolArgumentStarts(child)
			}
			if err := writeGrammarOrdered(out, child, key == "properties" && !properties); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	case []any:
		out.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				out.WriteByte(',')
			}
			if err := writeGrammarOrdered(out, item, false); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	default:
		return writeGrammarScalar(out, x)
	}
	return nil
}

// Grammar hosts accept the union of these equivalent schemas. Each optional
// scalar can be emitted first without dropping a preceding optional parameter.
// Bound expansion to flat objects of at most six fields; never duplicate
// large layouts, array bodies or nested input schemas.
func grammarToolArgumentStarts(value any) any {
	schema, ok := value.(*orderedObject)
	if !ok {
		return value
	}
	props, ok := schema.values["properties"].(*orderedObject)
	if !ok || len(props.keys) > 6 {
		return value
	}
	if _, document := props.values["filename"]; document {
		return value
	}
	required := map[string]bool{}
	if names, ok := schema.values["required"].([]any); ok {
		for _, name := range names {
			if key, ok := name.(string); ok {
				required[key] = true
			}
		}
	}
	optional := []string{}
	for _, key := range props.keys {
		property, ok := props.values[key].(*orderedObject)
		if !ok {
			return value
		}
		switch property.values["type"] {
		case "string", "integer", "number", "boolean", "null":
		default:
			return value
		}
		if !required[key] {
			optional = append(optional, key)
		}
	}
	if len(optional) < 2 {
		return value
	}
	reverse := append([]string(nil), optional...)
	for i, j := 0, len(reverse)-1; i < j; i, j = i+1, j-1 {
		reverse[i], reverse[j] = reverse[j], reverse[i]
	}
	choices := []any{}
	seen := map[string]bool{}
	for _, order := range [][]string{optional, reverse} {
		for start := range order {
			keys := []string{}
			for _, key := range props.keys {
				if required[key] {
					keys = append(keys, key)
				}
			}
			keys = append(keys, order[start:]...)
			keys = append(keys, order[:start]...)
			encoded, _ := json.Marshal(keys)
			if seen[string(encoded)] {
				continue
			}
			seen[string(encoded)] = true
			values := map[string]any{}
			for key, value := range schema.values {
				values[key] = value
			}
			values["properties"] = &orderedObject{keys: keys, values: props.values}
			choices = append(choices, &orderedObject{keys: schema.keys, values: values})
		}
	}
	return &orderedObject{keys: []string{"anyOf"}, values: map[string]any{"anyOf": choices}}
}

func grammarDocumentFieldRank(name string) int {
	switch name {
	case "filename":
		return 0
	case "title":
		return 1
	case "destination":
		return 2
	case "project_id":
		return 3
	case "auto_layout":
		return 4
	case "layout_options":
		return 5
	case "nodes":
		return 7
	case "edges":
		return 8
	case "xml":
		return 9
	}
	return 6
}

// Scalars are written as the source spelled them: no HTML escaping.
func writeGrammarScalar(out *bytes.Buffer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return err
	}
	out.Truncate(out.Len() - 1) // Encode appends a newline.
	return nil
}
