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
// Other fields keep their authored order; validation semantics are unchanged.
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
	var out bytes.Buffer
	if writeGrammarOrdered(&out, value, false) != nil {
		return raw
	}
	return out.Bytes()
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
			if err := writeGrammarOrdered(out, x.values[key], key == "properties" && !properties); err != nil {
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
