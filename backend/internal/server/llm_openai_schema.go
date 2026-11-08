package server

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Hosted OpenAI rejects unions and other composition keywords at the root.
// Keep the exact generated contract nested in a transport-only object rather
// than flattening branches or falling back to unvalidated JSON mode.
func openAIResponseSchema(raw json.RawMessage) (json.RawMessage, bool) {
	var schema M
	check(json.Unmarshal(raw, &schema))
	wrap := false
	for _, key := range []string{"anyOf", "oneOf", "allOf", "enum", "const", "not"} {
		if _, ok := schema[key]; ok {
			wrap = true
		}
	}
	if !wrap {
		return raw, false
	}
	var relocate func(any)
	relocate = func(value any) {
		switch v := value.(type) {
		case map[string]any:
			if ref, ok := v["$ref"].(string); ok && (ref == "#" || strings.HasPrefix(ref, "#/")) {
				v["$ref"] = "#/properties/response" + strings.TrimPrefix(ref, "#")
			}
			for _, child := range v {
				relocate(child)
			}
		case []any:
			for _, child := range v {
				relocate(child)
			}
		}
	}
	relocate(map[string]any(schema))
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

func parseOpenAIResponse(content, schema string) (M, error) {
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &envelope) != nil || len(envelope) != 1 || envelope["response"] == nil {
		return nil, &llmFailure{message: "Ответ модели не соответствует объектной оболочке OpenAI"}
	}
	return parseLLMContent(string(envelope["response"]), schema)
}
