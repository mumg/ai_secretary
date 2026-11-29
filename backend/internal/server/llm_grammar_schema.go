package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// A JSON Schema `pattern` is a search: "ends with .docx" accepts every name
// with that extension. Hosts compile the pattern as a whole-string match and
// read the same contract as "the extension alone", so a grammar-constrained
// model can only offer ".docx". The wire pattern states the search explicitly.
// A negated pattern keeps its authored form: dropping or re-reading it would
// turn the exclusion into a different rule.
func grammarSearchPattern(pattern string) string {
	start := strings.HasPrefix(pattern, "^") || strings.HasPrefix(pattern, `\A`)
	end := strings.HasSuffix(pattern, "$") || strings.HasSuffix(pattern, `\z`) || strings.HasSuffix(pattern, `\Z`)
	if start && end {
		return pattern
	}
	var result strings.Builder
	if start {
		result.WriteString(`(?:`)
	} else {
		result.WriteString(`[\s\S]*(?:`)
	}
	result.WriteString(pattern)
	result.WriteString(`)`)
	if !end {
		result.WriteString(`[\s\S]*`)
	}
	return result.String()
}

// Compatible grammar compilers expand bounded strings into repetitions and
// can lose the JSON boundary for wildcard/negated regex classes (a drawio
// filename alone reproduces it). XGrammar also rejects a pattern combined
// with length bounds on the same string. Relax only the wire schema, keeping
// tool/argument unions and validating the original contract before dispatch.
// A search pattern needs that leading wildcard and is validated by the
// application as well. Preserve authored property order for models.
func ollamaGrammarSchema(schema json.RawMessage) json.RawMessage {
	return llmGrammarSchema(schema, grammarCompatible)
}

// Use the structural subset of JSON Schema for vLLM's automatic backend
// selection. Semantic constraints are enforced by the application validator.
func vllmGrammarSchema(schema json.RawMessage) json.RawMessage {
	return llmGrammarSchema(schema, grammarVLLM)
}

// A host with a strict response schema keeps every keyword. Only the search
// meaning of a pattern is made explicit there.
func searchGrammarSchema(schema json.RawMessage) json.RawMessage {
	return llmGrammarSchema(schema, grammarStrict)
}

type grammarHost uint8

const (
	grammarStrict grammarHost = iota
	grammarCompatible
	grammarVLLM
)

func llmGrammarSchema(schema json.RawMessage, host grammarHost) json.RawMessage {
	vllm := host == grammarVLLM
	decoder := json.NewDecoder(bytes.NewReader(schema))
	decoder.UseNumber()
	changed := false
	type member struct {
		key   string
		value []byte
	}
	var rewrite func(bool, bool, bool) ([]byte, error)
	rewrite = func(schema, schemaMap, negated bool) ([]byte, error) {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		delimiter, container := token.(json.Delim)
		if !container {
			return json.Marshal(token)
		}
		var members []member
		hasPattern := false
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
			value, err := rewrite(childSchema, childMap, negated || schema && key == "not")
			if err != nil {
				return nil, err
			}
			if vllm && schema && delimiter == '{' && !vllmGrammarKeyword(key) {
				changed = true
				continue
			}
			if host == grammarStrict {
				if schema && key == "pattern" {
					var pattern string
					if !negated && json.Unmarshal(value, &pattern) == nil {
						if searched := grammarSearchPattern(pattern); searched != pattern {
							value, err = json.Marshal(searched)
							if err != nil {
								return nil, err
							}
							changed = true
						}
					}
				}
				members = append(members, member{key, value})
				continue
			}
			if schema && key == "uniqueItems" {
				// vLLM grammar backends can reject the entire request on this
				// keyword. The original schema still validates uniqueness.
				changed = true
				continue
			}
			if schema && key == "maxLength" {
				if limit, err := strconv.Atoi(string(value)); err == nil && limit >= 2000 {
					changed = true
					continue
				}
			}
			if schema && key == "pattern" {
				var pattern string
				if json.Unmarshal(value, &pattern) == nil {
					if !negated {
						pattern = grammarSearchPattern(pattern)
					}
					if grammarPatternNeedsRuntimeValidation(pattern) {
						changed = true
						continue
					}
				}
				hasPattern = true
			}
			members = append(members, member{key, value})
		}
		end, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		closing, ok := end.(json.Delim)
		if !ok || delimiter == '{' && closing != '}' || delimiter == '[' && closing != ']' {
			return nil, fmt.Errorf("invalid schema container")
		}
		var output bytes.Buffer
		output.WriteByte(byte(delimiter))
		for _, field := range members {
			if host != grammarStrict && hasPattern && (field.key == "minLength" || field.key == "maxLength") {
				changed = true
				continue
			}
			if output.Len() > 1 {
				output.WriteByte(',')
			}
			if delimiter == '{' {
				encoded, _ := json.Marshal(field.key)
				output.Write(encoded)
				output.WriteByte(':')
			}
			output.Write(field.value)
		}
		output.WriteByte(byte(closing))
		return output.Bytes(), nil
	}
	result, err := rewrite(true, false, false)
	if err != nil || !changed {
		return schema
	}
	return result
}

func vllmGrammarKeyword(key string) bool {
	switch key {
	case "$ref", "$defs", "definitions", "title", "description",
		"type", "enum", "const", "properties", "required", "additionalProperties",
		"items", "prefixItems", "minItems", "maxItems", "anyOf", "oneOf":
		return true
	default:
		return false
	}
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
