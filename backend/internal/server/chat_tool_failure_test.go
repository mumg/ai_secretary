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
	if problem := chatToolRepeatProblem(str(tool, "id"), args, tool, observations); !strings.Contains(problem, "Markdown") {
		t.Fatal("same invalid input may run again after rediscovery:", problem)
	}
	if problem := chatToolRepeatProblem(str(tool, "id"), M{"file_id": "synthetic-diagram", "page": 0}, tool, observations); problem != "" {
		t.Fatal("corrected input blocked:", problem)
	}
	observations[0]["errors"] = []M{{"error": "Temporary provider unavailable"}}
	if problem := chatToolRepeatProblem(str(tool, "id"), args, tool, observations); problem != "" {
		t.Fatal("transient read failure treated as invalid input:", problem)
	}
}
