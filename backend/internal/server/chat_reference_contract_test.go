package server

import (
	"encoding/json"
	"os"
	"testing"
)

func TestChatDiscoveryKeepsSiblingContextContracts(t *testing.T) {
	var raw []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &raw))
	selected := []M{}
	for _, id := range []string{"create_presentation", "inspect_presentation_slide", "preview_presentation", "read_presentation"} {
		for _, tool := range raw {
			if tool["id"] == id {
				selected = append(selected, tool)
			}
		}
	}
	catalog := []M{}
	for _, component := range pluginToolComponents(M{"id": "synthetic_office", "tools": selected, "file_transport": "binary"}) {
		catalog = append(catalog, M{"id": "synthetic_office:" + str(component, "id"), "name": component["name"], "instructions": component["llm_instructions"], "input_schema": component["parameters_schema"], "output_schema": component["output_schema"], "supports_context_reference": toolAcceptsContextReference(component)})
	}
	available := chatAvailableTools(catalog, catalog, 32768)
	preview := chatCatalogTool(available, "synthetic_office:preview_presentation")
	if preview == nil || chatCatalogTool(available, "synthetic_office:read_presentation") == nil {
		t.Fatal("a broad search loses its sibling preview or file reader")
	}
	args := M{"resource_id": "00000000-0000-4000-8000-000000000001", "draft_revision": 1}
	if !workflowValidateSchema(obj(preview, "input_schema"), args) {
		t.Fatal("preview contract rejects its draft resource identifier")
	}
	if obj(obj(preview, "input_schema"), "properties")["slides"] != nil {
		t.Fatal("the sibling contract repeats the entire inline document schema")
	}
}

func TestChatDiscoveryDoesNotPromoteAnotherDocumentFamily(t *testing.T) {
	var raw []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &raw))
	catalog := []M{}
	for _, id := range []string{"create_document", "create_presentation", "preview_presentation", "put_presentation_slide"} {
		for _, component := range pluginToolComponents(M{"id": "synthetic_office", "tools": raw, "file_transport": "binary"}) {
			if component["id"] == id {
				catalog = append(catalog, M{"id": "synthetic_office:" + str(component, "id"), "instructions": component["llm_instructions"], "input_schema": component["parameters_schema"], "output_schema": component["output_schema"], "supports_context_reference": toolAcceptsContextReference(component)})
			}
		}
	}
	available := chatAvailableTools(catalog, catalog, 32768)
	if chatCatalogTool(available, "synthetic_office:create_document") == nil {
		t.Fatal("primary Word contract was lost")
	}
	if chatCatalogTool(available, "synthetic_office:create_presentation") != nil {
		t.Fatal("unrelated large presentation family was promoted behind a Word step")
	}
}
