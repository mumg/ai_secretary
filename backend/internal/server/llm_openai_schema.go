package server

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Hosted OpenAI rejects unions and other composition keywords at the root.
// Keep the decision contract nested instead of flattening its branches.
// Unsupported generation constraints are still enforced by local validation.
func openAIResponseSchema(raw json.RawMessage) (json.RawMessage, bool) {
	var schema M
	check(json.Unmarshal(raw, &schema))
	wrap := false
	for _, key := range []string{"anyOf", "oneOf", "allOf", "enum", "const", "not"} {
		if _, ok := schema[key]; ok {
			wrap = true
		}
	}
	changed := false
	var relocate func(any)
	relocate = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if _, exists := v["uniqueItems"]; exists {
				// Not supported by some OpenAI-compatible grammar compilers.
				// The original response schema checks uniqueness after parsing.
				delete(v, "uniqueItems")
				changed = true
			}
			if ref, ok := v["$ref"].(string); wrap && ok && (ref == "#" || strings.HasPrefix(ref, "#/")) {
				v["$ref"] = "#/properties/response" + strings.TrimPrefix(ref, "#")
			}
			// Visit schema positions only: property names and literal values in
			// enum/const/default/examples must retain their original contents.
			for _, key := range []string{"properties", "patternProperties", "$defs", "definitions", "dependentSchemas", "dependencies"} {
				if children, ok := v[key].(map[string]any); ok {
					for _, child := range children {
						relocate(child)
					}
				}
			}
			for _, key := range []string{"anyOf", "oneOf", "allOf", "prefixItems", "items", "additionalItems", "additionalProperties", "unevaluatedItems", "unevaluatedProperties", "contains", "not", "if", "then", "else", "propertyNames", "contentSchema"} {
				relocate(v[key])
			}
		case []any:
			for _, child := range v {
				relocate(child)
			}
		}
	}
	relocate(map[string]any(schema))
	if !wrap {
		if changed {
			return workflowJSON(schema), false
		}
		return raw, false
	}
	return workflowJSON(M{"type": "object", "additionalProperties": false,
		"required": []string{"response"}, "properties": M{"response": schema}}), true
}

var openAIResponsePrefix = regexp.MustCompile(`^\s*\{\s*"response"\s*:\s*`)

// Preserve incremental public progress without exposing the transport wrapper.
// A complete nested object excludes the final outer brace; an incomplete one
// is forwarded as a prefix for the existing partial-JSON progress parser.
func openAIResponseProgress(content string) string {
	index := openAIResponsePrefix.FindStringIndex(content)
	if index == nil {
		return ""
	}
	inner := content[index[1]:]
	var value json.RawMessage
	if json.NewDecoder(strings.NewReader(inner)).Decode(&value) == nil {
		return string(value)
	}
	return inner
}

func parseOpenAIResponse(content, schema string, resolvers ...func(M) (M, error)) (M, error) {
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &envelope) != nil {
		if extracted, problem := llmJSONObject(content); problem == "" {
			_ = json.Unmarshal([]byte(extracted), &envelope)
		}
	}
	if len(envelope) != 1 || envelope["response"] == nil {
		if chatStepResponseSchema(schema) {
			return nil, &llmFailure{message: "Ответ модели не соответствует объектной оболочке OpenAI: верни один JSON-объект с единственным полем response", invalidDecision: M{"unparsed_response": content}}
		}
		return nil, &llmFailure{message: "Ответ модели не соответствует объектной оболочке OpenAI"}
	}
	return parseLLMContent(string(envelope["response"]), schema, resolvers...)
}
