//go:build live_llm

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Replay a captured synthetic planning input without executing its proposed
// tools. This isolates causal understanding from file rendering and reviews.
func TestLiveChatAppliedPatchSelectsRemainingAction(t *testing.T) {
	file := os.Getenv("LIVE_CHAT_DECISION_FIXTURE")
	if file == "" {
		t.Skip("Set LIVE_CHAT_DECISION_FIXTURE to an isolated synthetic decision capture")
	}
	var fixture M
	check(json.Unmarshal(must(os.ReadFile(file)), &fixture))
	// The captured input predates the bounded delta field. Derive it from the
	// captured actual before/after values using the same save implementation.
	prior := obj(fixture, "input")
	oldObservations := workflowRecords(obj(fixture, "before_input")["observations"])
	if len(oldObservations) > 0 {
		old := obj(oldObservations[0], "result")["value"]
		rows := workflowRecords(prior["observations"])
		for _, row := range rows {
			if saved := obj(row, "saved_state"); row["tool_id"] == "core.chat_context.save" && len(saved) > 0 {
				delta := chatContextChanges(M{"slides": []any{nil, old}}, M{"slides": []any{nil, saved["value"]}})
				delta["from_revision"], delta["to_revision"] = obj(row, "arguments")["revision"], saved["revision"]
				saved["applied_changes"] = delta
			}
		}
		prior["observations"] = rows
	}
	s := livePreviewServer(t)
	liveLLMWireTrace(t, s)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	for index := 0; index < 4; index++ {
		input, originalRow := workflowClone(obj(fixture, "input")), workflowClone(obj(fixture, "request"))
		if index == 3 {
			originalRow["user_updates"] = []M{{"text": "Теперь перенеси эту же иконку в левый нижний угол слайда. Остальное сохрани и покажи только слайд 2.", "at": "2026-11-02T05:00:00Z"}}
			input["user_updates"] = originalRow["user_updates"]
		}
		chatModelExecutionTimeline(input, originalRow)
		var result M
		policyJob(t, s, func(q *request) {
			result = must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Prompt: chatToolPrompt, Reasoning: os.Getenv("LIVE_CHAT_DECISION_REASONING") != "0", Input: q.chatTimeInput(input)}))
		})
		presentationWrite(filepath.Join(root, fmt.Sprintf("decision-%d.json", index+1)), result)
		calls := workflowRecords(result["calls"])
		if result["action"] == "call" {
			calls = []M{pick(result, "tool_id", "arguments")}
		}
		if index < 3 {
			context := workflowRecords(input["working_context"])[0]
			if len(calls) != 1 || calls[0]["tool_id"] != "microsoft_office:preview_pptx" || obj(calls[0], "arguments")["context_id"] != context["id"] || num(obj(calls[0], "arguments"), "context_revision") != num(context, "revision") || num(obj(calls[0], "arguments"), "page") != 2 {
				t.Errorf("Applied correction was replayed instead of showing its current version: %s", workflowJSON(result))
			}
		} else {
			if len(calls) == 0 {
				t.Error("New correction was treated as already completed", result)
			}
			for _, call := range calls {
				if call["tool_id"] != "core.chat_context.read" && call["tool_id"] != "core.chat_context.save" && call["tool_id"] != "core.tools.search" {
					t.Error("A newer user correction was skipped", result)
				}
			}
		}
	}
}
