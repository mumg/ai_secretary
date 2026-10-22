package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowPluginInstructionsRequiredOnPackageInstall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "synthetic.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/confluence/build_plugin.py", "--output", path).CombinedOutput(); err != nil {
		t.Fatalf("build package: %v %s", err, output)
	}
	raw, err := os.ReadFile(path)
	check(err)
	manifest, _, err := inspectPluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if instructions := manifest.SourceCapabilities[0].WorkflowComponents[0].LLMInstructions; !strings.Contains(instructions, "context.body") || !strings.Contains(instructions, "индекс 0") {
		t.Fatal("Bundled provider has no integration instructions", instructions)
	}
	for _, invalid := range []string{"", "   ", strings.Repeat("я", 16001), "instruction\x00invalid"} {
		for _, level := range []string{"source", "package"} {
			edited := rewritePluginManifest(t, raw, func(m M) {
				capabilities := workflowRecords(m["source_capabilities"])
				components := workflowRecords(capabilities[0]["workflow_components"])
				if level == "source" {
					components[0]["llm_instructions"] = invalid
					capabilities[0]["workflow_components"] = components
					m["source_capabilities"] = capabilities
				} else {
					components[0]["llm_instructions"] = invalid
					m["workflow_components"] = components
				}
			})
			if _, _, err := inspectPluginPackage(edited); err == nil {
				t.Fatalf("Accepted missing/invalid %s integration instructions", level)
			}
		}
	}
}

func TestWorkflowPluginInstructionsReachActualEditorModel(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_guidance", "label": "Synthetic transform", "permissions": []string{pluginWorkflowExecute}}, 201)
	instructions := "Сначала core.set записывает context.proposal. Вызывай компонент с mode=prepare. Выход 0 — готово; результат context.receipt. Не добавляй публикацию."
	component := M{"id": "transform", "name": "Synthetic transform", "description": "Processes a synthetic proposal", "llm_instructions": instructions, "version": 1, "icon": "assets/icon.png", "outputs": []string{"Done"}, "parameters_schema": M{"type": "object", "properties": M{"mode": M{"type": "string", "enum": []string{"prepare"}}}}, "context_schema": M{"type": "object"}, "reads": []string{"context.proposal"}, "writes": []string{"context.receipt"}, "idempotent": true, "simulation_safe": true}
	_, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET package_manifest=$2,package_sha256=$3 WHERE id=$1`, "synthetic_guidance", workflowJSON(M{"workflow_components": []M{component}}), strings.Repeat("a", 64))
	check(err)
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, graph)
	proposal := workflowDecode(workflowMap(graph))
	proposal.Nodes[1].Name = "Synthetic changed finish"
	calls := 0
	workflowPromptModel(t, s, func(payload M) M {
		calls++
		messages := workflowRecords(payload["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		found := false
		for _, c := range workflowRecords(input["components"]) {
			if c["id"] == "synthetic_guidance:transform" {
				found = true
				if c["llm_instructions"] != instructions || c["description"] != component["description"] || len(stringsArray(c["reads"])) != 1 || len(stringsArray(c["writes"])) != 1 || c["context_schema"] == nil || !boolean(c, "idempotent") || !boolean(c, "simulation_safe") {
					t.Error("Integration guidance/contract missing from actual model input", c)
				}
			}
		}
		if !found {
			t.Error("Plugin component absent from editor input")
		}
		if !strings.Contains(str(messages[0], "content"), "Plugin integration instructions") {
			t.Error("Editor skill does not describe plugin guidance")
		}
		return M{"summary": "Подготовлено изменение", "questions": []string{}, "graph": workflowMap(proposal)}
	})
	result := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Rename the synthetic finish", "revision": 2}, 200).(map[string]any))
	if calls != 1 || result["ready"] != true {
		t.Fatal(result, calls)
	}
}
