package server

import (
	"encoding/json"
	"strings"
)

// ArtifactIO describes orchestration, not format-specific conversion rules.
// Old packages omit it and keep their ordinary tools/workflow contract.
type artifactIO struct {
	Operation           string   `json:"operation"`
	InputKind           string   `json:"input_kind"`
	InputMediaTypes     []string `json:"input_media_types"`
	InputParameter      string   `json:"input_parameter,omitempty"`
	OutputKind          string   `json:"output_kind"`
	OutputMediaType     string   `json:"output_media_type"`
	UpdatesInput        bool     `json:"updates_input"`
	ResultSchema        M        `json:"result_schema,omitempty"`
	OutputReadable      bool     `json:"output_readable,omitempty"`
	OutputLanguage      string   `json:"output_language,omitempty"`
	ContentInstructions string   `json:"content_instructions,omitempty"`
	InputReadable       bool     `json:"input_readable,omitempty"`
}

func artifactIOSchema() M {
	return toolObject(M{
		"operation":            M{"type": "string", "enum": []string{"create", "transform", "render", "show", "inspect", "edit"}},
		"input_kind":           M{"type": "string", "enum": []string{"file", "value", "text"}},
		"input_media_types":    M{"type": "array", "minItems": 1, "maxItems": 16, "uniqueItems": true, "items": M{"type": "string", "minLength": 3, "maxLength": 200}},
		"input_parameter":      M{"type": "string", "pattern": "^[a-z][a-z0-9_]{0,63}$"},
		"output_kind":          M{"type": "string", "enum": []string{"file", "preview", "inspection"}},
		"output_media_type":    M{"type": "string", "minLength": 3, "maxLength": 200, "pattern": "^[^*]+/[^*]+$"},
		"updates_input":        M{"type": "boolean"},
		"result_schema":        M{"type": "object"},
		"output_readable":      M{"type": "boolean"},
		"output_language":      M{"type": "string", "pattern": "^[a-z0-9_-]{1,32}$"},
		"input_readable":       M{"type": "boolean"},
		"content_instructions": M{"type": "string", "maxLength": 12000},
	}, "operation", "input_kind", "input_media_types", "output_kind", "output_media_type", "updates_input")
}

func validArtifactIO(value *artifactIO, input M, binary bool, preview string) bool {
	if value == nil {
		return true
	}
	var data M
	checkJSON := workflowJSON(value)
	if json.Unmarshal(checkJSON, &data) != nil || !workflowValidateSchema(artifactIOSchema(), data) {
		return false
	}
	if value.InputKind == "file" || value.InputKind == "text" {
		if value.InputParameter == "" || str(obj(obj(input, "properties"), value.InputParameter), "type") != "string" {
			return false
		}
	} else if value.InputParameter != "" || obj(input, "properties")["context_id"] == nil || obj(input, "properties")["context_revision"] == nil {
		return false
	}
	if value.OutputKind == "preview" && preview == "" || value.OutputKind == "file" && !binary || value.OutputKind == "inspection" && (binary || preview != "") {
		return false
	}
	if value.UpdatesInput && (value.OutputKind != "file" || value.InputKind != "file") {
		return false
	}
	if value.OutputKind == "preview" && (preview == "pages" || preview == "slides") && value.OutputMediaType != "image/png" {
		return false
	}
	if value.OutputReadable && value.OutputKind != "file" || value.OutputLanguage != "" && !value.OutputReadable || value.InputReadable && value.InputKind == "value" {
		return false
	}
	if len(value.ResultSchema) > 0 {
		if len(workflowJSON(value.ResultSchema)) > 64<<10 {
			return false
		}
		if _, err := workflowCompileSchema(value.ResultSchema); err != nil {
			return false
		}
	}
	for _, media := range append(append([]string{}, value.InputMediaTypes...), value.OutputMediaType) {
		if !strings.Contains(media, "/") || strings.ContainsAny(media, "\r\n\x00") {
			return false
		}
	}
	return true
}
