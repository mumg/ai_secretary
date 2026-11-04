package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// llama.cpp expands bounded strings into grammar repetitions and rejects large
// counts (including exactly 2000). Ollama receives the same object/union shape
// without those upper bounds. The original schema still validates every answer
// before the executor can use it. Preserve authored property order for models.
func ollamaGrammarSchema(schema json.RawMessage) json.RawMessage {
	decoder := json.NewDecoder(bytes.NewReader(schema))
	decoder.UseNumber()
	changed := false
	var rewrite func() ([]byte, error)
	rewrite = func() ([]byte, error) {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		delimiter, container := token.(json.Delim)
		if !container {
			return json.Marshal(token)
		}
		var output bytes.Buffer
		output.WriteByte(byte(delimiter))
		count := 0
		for decoder.More() {
			key := ""
			if delimiter == '{' {
				token, err = decoder.Token()
				if err != nil {
					return nil, err
				}
				key = token.(string)
			}
			value, err := rewrite()
			if err != nil {
				return nil, err
			}
			if key == "maxLength" {
				if limit, err := strconv.Atoi(string(value)); err == nil && limit >= 2000 {
					changed = true
					continue
				}
			}
			if count > 0 {
				output.WriteByte(',')
			}
			if delimiter == '{' {
				encoded, _ := json.Marshal(key)
				output.Write(encoded)
				output.WriteByte(':')
			}
			output.Write(value)
			count++
		}
		end, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		closing, ok := end.(json.Delim)
		if !ok || delimiter == '{' && closing != '}' || delimiter == '[' && closing != ']' {
			return nil, fmt.Errorf("invalid schema container")
		}
		output.WriteByte(byte(closing))
		return output.Bytes(), nil
	}
	result, err := rewrite()
	if err != nil || !changed {
		return schema
	}
	return result
}
