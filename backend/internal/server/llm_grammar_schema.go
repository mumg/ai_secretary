package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Compatible grammar compilers expand bounded strings into repetitions and
// can lose the JSON boundary for wildcard/negated regex classes (a drawio
// filename alone reproduces it). This is a wire-only relaxation: retain the
// tool/argument unions and validate the original contract before dispatch.
// Preserve authored property order for models.
func ollamaGrammarSchema(schema json.RawMessage) json.RawMessage {
	decoder := json.NewDecoder(bytes.NewReader(schema))
	decoder.UseNumber()
	changed := false
	var rewrite func(bool, bool) ([]byte, error)
	rewrite = func(schema, schemaMap bool) ([]byte, error) {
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
			childSchema, childMap := schema && grammarSchemaChild(key), schema && grammarSchemaMap(key)
			if schemaMap || delimiter == '[' {
				childSchema = schemaMap || schema
			}
			value, err := rewrite(childSchema, childMap)
			if err != nil {
				return nil, err
			}
			if schema && key == "maxLength" {
				if limit, err := strconv.Atoi(string(value)); err == nil && limit >= 2000 {
					changed = true
					continue
				}
			}
			if schema && key == "pattern" {
				var pattern string
				if json.Unmarshal(value, &pattern) == nil && grammarPatternNeedsRuntimeValidation(pattern) {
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
	result, err := rewrite(true, false)
	if err != nil || !changed {
		return schema
	}
	return result
}

func grammarSchemaMap(key string) bool {
	switch key {
	case "properties", "patternProperties", "$defs", "definitions", "dependentSchemas":
		return true
	}
	return false
}

func grammarSchemaChild(key string) bool {
	switch key {
	case "items", "prefixItems", "anyOf", "oneOf", "allOf", "additionalItems", "additionalProperties", "unevaluatedItems", "unevaluatedProperties", "contains", "not", "if", "then", "else", "propertyNames", "contentSchema":
		return true
	}
	return false
}

// Compatible hosts lose the JSON boundary with these wildcard classes.
// Keep fixed strings and positive classes, including plan IDs.
func grammarPatternNeedsRuntimeValidation(pattern string) bool {
	if strings.Contains(pattern, "[^") || strings.Contains(pattern, `[\s\S]`) {
		return true
	}
	escaped, class := false, false
	for _, c := range pattern {
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '[' {
			class = true
		} else if c == ']' {
			class = false
		} else if c == '.' && !class {
			return true
		}
	}
	return false
}
