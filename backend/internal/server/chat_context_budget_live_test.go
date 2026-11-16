//go:build live_llm

package server

import (
	"strings"
	"testing"
)

// Diagnostic replay of the failing decision, rather than a new user journey.
// Sources are fictional and actually read by the core in an isolated schema.
func TestLiveChatContextPreparationBudgetReplay(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", "Какая версия DemoStore указана в карточке склада?", false)
	calls := []M{}
	for i := 0; i < 5; i++ {
		text := strings.Repeat("Нейтральные сведения учебного документа. ", 350)
		if i == 0 {
			text += "\nВ карточке склада указано: DemoStore, версия 16.4."
		}
		entry := memoryFixture(t, s, "Учебная карточка", text, "ACTIVE", nil, nil)
		calls = append(calls, M{"tool_id": "core.memory.read", "arguments": M{"id": entry["id"], "offset": 0, "limit": 16000}})
	}
	observations := []M{}
	for i := 0; i < 3; i++ {
		runID := previewRun(t, s, turn, "core.memory.read", obj(calls[0], "arguments"))
		artifactTestJob(t, s, func(q *request) {
			value := obj(obj(q.wfOne("SELECT output FROM wf_runs WHERE id=$1", runID), "output"), "context")["tool_result"]
			observations = append(observations, M{"tool_id": "core.memory.read", "run_id": runID, "arguments": calls[0]["arguments"], "result": value, "status": "COMPLETED"})
		})
	}
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": turn["id"]}
		agent := M{}
		q.chatPrepareContext(M{"calls": calls}, agent, turn)
		cfg := q.llmConfig()
		q.server.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": 65536, "known": false, "source": "diagnostic_checkpoint"})
		input := M{"user_request": turn["query"], "pipeline_phase": "assessment", "context_preparation": agent["context_preparation"], "observations": q.chatPolicyObservations(observations)}
		call := AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatStepFinal", Prompt: chatPipelinePrompt("assessment", input), Input: input, Reasoning: false}
		packed, _, err := q.chatLLMInput(call, cfg, 0)
		if err != nil {
			t.Fatal(err)
		}
		window := obj(obj(M{"input": packed}, "input"), "context_window")
		if !boolean(window, "compacted") || num(window, "input_tokens_estimated")+num(window, "output_tokens_reserved") > 65536 {
			t.Fatal("replay did not exercise the failing packing path", window)
		}
		packedInput := obj(M{"input": packed}, "input")
		projected := workflowRecords(packedInput["observations"])
		if len(projected) != 3 || !boolean(projected[0], "context_compacted") || len(obj(obj(projected[0], "result"), "same_result_as")) == 0 {
			t.Fatal("replay did not deduplicate real completed result bodies")
		}
		answer, err := q.analysisValue(call)
		if err != nil {
			t.Fatal(err)
		}
		if answer["action"] != "answer" || !strings.Contains(str(answer, "answer"), "16.4") || !strings.Contains(str(answer, "answer"), "DemoStore") {
			t.Fatal("model lost the freshly delivered source fact", answer["action"])
		}
		journeyArtifact(t, "context-budget-replay", M{"window": window, "decision": answer, "source_count": len(calls)})
		t.Logf("Real LLM answered from the newest page after packing %.0f -> %.0f estimated tokens", num(window, "input_tokens_before"), num(window, "input_tokens_estimated"))
	})
}
