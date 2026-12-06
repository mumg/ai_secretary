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

func TestSlideRepairsCountOnlyInspectedRevisions(t *testing.T) {
	rows := []M{}
	for i, score := range []float64{40, 40, 65, 58, 65, 64} {
		if i > 0 {
			rows = append(rows, M{"base_revision": i})
			if advice := chatSlideRepairProblem(rows); !strings.Contains(advice, "проверь") {
				t.Fatal("missing inspection", advice)
			}
		}
		check := M{"inspected": false, "inspected_revision": i + 1, "score": score}
		rows = append(rows, check, check)
		advice := chatSlideRepairProblem(rows)
		if i < 5 && advice != "" || i == 5 && !strings.Contains(advice, "64%") {
			t.Fatal(i, advice)
		}
	}
}

func TestChatSlideRepairReceipts(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		def := q.workflowDefinition("builtin.chat")
		g := workflowLinear([]string{"core.trigger", "core.finish"})
		env := workflowEventEnvelope(M{})
		requestID, resource := newID(), newID()
		root := q.workflowStart(def, g, g.Nodes[0].ID, env, newID(), "live", "chat", requestID, "", nil)
		args := M{"resource_id": resource, "slide_number": 2}
		record := func(method string, revision, score int) {
			child := q.workflowStart(def, g, g.Nodes[0].ID, env, newID(), "live", "chat", requestID, "", root["id"])
			graph := workflowLinear([]string{"core.trigger", "synthetic:" + method, "core.finish"})
			graph.Nodes[1].Parameters = workflowClone(args)
			result := M{"ok": false, "score": score, "slide_revision": revision}
			if method == "put" {
				graph.Nodes[1].Parameters["slide_revision"] = revision
				result = M{"inspection_required": true}
			}
			q.wfExec("UPDATE wf_runs SET graph=$2,output=$3,state='COMPLETED',created_at=clock_timestamp() WHERE id=$1", child["id"], workflowJSON(graph), workflowJSON(M{"context": M{"tool_result": result}}))
		}
		record("inspect", 1, 80)
		for revision := 1; revision <= 3; revision++ {
			record("put", revision, 0)
			if problem := q.chatSlideRepairAdvice(requestID, "synthetic:put", args); !strings.Contains(problem, "проверь") {
				t.Fatal("expected current revision to require inspection", problem)
			}
			record("inspect", revision+1, 60)
		}
		if problem := q.chatSlideRepairAdvice(requestID, "synthetic:put", args); !strings.Contains(problem, "60%") || !strings.Contains(problem, "80%") {
			t.Fatal("expected final and best score", problem)
		}
		args["slide_number"] = 1
		if problem := q.chatSlideRepairAdvice(requestID, "synthetic:put", args); problem != "" {
			t.Fatal("other slide blocked", problem)
		}
	})
}
