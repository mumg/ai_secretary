package server

import (
	"strings"
	"testing"
)

func TestChatInvalidToolInputDoesNotRepeatAfterCatalogSearch(t *testing.T) {
	args := M{"file_id": "synthetic-guidance", "page": 0}
	tool := M{"id": "synthetic:inspect", "side_effects": false}
	observations := []M{
		{"tool_id": tool["id"], "arguments": args, "status": "FAILED", "result": nil,
			"errors": []M{{"error": "Invalid tool input: Expected a diagram, received Markdown"}}},
		{"tool_id": "core.tools.search", "arguments": M{"query": "diagram tools"}, "status": "COMPLETED", "result": M{}},
	}
	model := chatModelObservations(observations)
	if !strings.Contains(string(workflowJSON(model)), "received Markdown") {
		t.Fatal("failure cause missing from model context")
	}
	// The executor checks the durable observations, not the planner projection.
	if problem := chatToolRepeatProblem(str(tool, "id"), args, []M{tool}, observations); !strings.Contains(problem, "Markdown") {
		t.Fatal("same invalid input may run again after rediscovery:", problem)
	}
	if problem := chatToolRepeatProblem(str(tool, "id"), M{"file_id": "synthetic-diagram", "page": 0}, []M{tool}, observations); problem != "" {
		t.Fatal("corrected input blocked:", problem)
	}
	observations[0]["errors"] = []M{{"error": "Temporary provider unavailable"}}
	if problem := chatToolRepeatProblem(str(tool, "id"), args, []M{tool}, observations); problem != "" {
		t.Fatal("transient read failure treated as invalid input:", problem)
	}
}

func TestChatRepeatAfterResourceCorrection(t *testing.T) {
	read := M{"id": "sample:inspect", "side_effects": false}
	write := M{"id": "sample:replace", "side_effects": true}
	save := M{"id": "sample:export", "side_effects": true, "idempotent": true}
	resource := M{"resource_id": "draft-a"}
	inspectArgs := M{"resource_id": "draft-a", "part": 2}
	saveArgs := M{"resource_id": "draft-a", "filename": "example"}
	var observations []M
	for n := 0; n < 32; n++ {
		if problem := chatToolRepeatProblem(str(read, "id"), inspectArgs, []M{read, write, save}, observations); problem != "" {
			t.Fatalf("inspection %d on the same revision was blocked: %s", n+1, problem)
		}
		observations = append(observations, M{"tool_id": read["id"], "arguments": inspectArgs, "status": "COMPLETED", "result": M{"ok": false}})
	}
	rejected := M{"tool_id": save["id"], "arguments": saveArgs, "status": "FAILED", "errors": []M{{"error": "Invalid tool input: inspection required"}}}
	observations = append(observations, rejected)
	canStart := func(tool, args M) bool {
		return chatToolRepeatProblem(str(tool, "id"), args, []M{read, write, save}, observations) == ""
	}
	observations = append(observations, M{"tool_id": write["id"], "arguments": M{"resource_id": "draft-b"}, "status": "COMPLETED"},
		M{"tool_id": write["id"], "arguments": resource, "status": "FAILED"})
	if canStart(save, saveArgs) {
		t.Fatal("unrelated or failed edits allowed a previously rejected export")
	}
	observations = append(observations, M{"tool_id": write["id"], "arguments": resource, "status": "COMPLETED"})
	if !canStart(read, inspectArgs) {
		t.Error("inspection of the corrected resource is blocked by earlier inspections")
	}
	observations = append(observations, M{"tool_id": read["id"], "arguments": inspectArgs, "status": "COMPLETED", "result": M{"ok": true}})
	if !canStart(save, saveArgs) {
		t.Error("export after correction and successful inspection is blocked by the old validation failure")
	}
	corrected := observations
	for _, status := range []string{"COMPLETED", "UNKNOWN"} {
		observations = append(corrected, M{"tool_id": save["id"], "arguments": saveArgs, "status": status},
			M{"tool_id": write["id"], "arguments": resource, "status": "COMPLETED"})
		if canStart(save, saveArgs) {
			t.Fatalf("correction allowed duplicate export after %s", status)
		}
	}
}
