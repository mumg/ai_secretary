//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"testing"
)

// Resume only the failed preview step. The already-created six-node diagram
// is imported as a fixture; neither the application nor intent/planning runs.
func TestLiveHeadlessDrawioPreviewPageRepair(t *testing.T) {
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", "переведи в drawio", false)
	var file, decision M
	var observations []M
	step := M{"id": "show_result", "title": "Показать результат в чате", "expected_result": "Диаграмма draw.io показана в чате предпросмотром"}
	plan := M{"steps": []M{step}, "cursor": 0}
	policyJob(t, s, func(q *request) {
		file = q.pluginFileSave(q.pluginFileOwner("drawio"), M{"filename": "c4-context-ecommerce.drawio"}, must(os.ReadFile("../../../regression/fixtures/drawio-preview-context.drawio")), nil)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", turn["session_id"], file["id"])
		tools := []M{}
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "drawio:preview_drawio" {
				tools = append(tools, tool)
			}
		}
		if len(tools) != 1 {
			t.Fatal("preview tool is unavailable")
		}
		observations = []M{
			{"tool_id": "drawio:create_drawio", "status": "COMPLETED", "result": file, "execution_step_id": "create_drawio"},
			{"tool_id": "drawio:preview_drawio", "status": "invalid_call", "arguments": M{"file_id": file["id"], "page": M{"const": "all"}}, "error": "Аргументы не соответствуют контракту drawio:preview_drawio: /page: got object, want integer; /page: value must be 'all'", "execution_step_id": step["id"]},
		}
		input := M{"pipeline_phase": "execution", "execution_step": step, "execution_plan": plan, "tools": tools, "user_request": turn["query"], "understanding": M{"goal": "Перевести ранее показанную архитектуру e-commerce C4 уровня 1 в draw.io и показать диаграмму в чате"}, "observations": observations}
		var err error
		decision, err = q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Reasoning: true, Prompt: chatPipelinePrompt("execution", input), Input: input})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "preview-page-repair", M{"input": input, "decision": decision})
		var generation M
		check(json.Unmarshal(generationSchema("ChatStepPlan", input), &generation))
		if problem := workflowSchemaProblem(generation, decision); problem != "" {
			t.Fatal("invalid preview decision", problem)
		}
		calls := workflowRecords(decision["calls"])
		if decision["action"] != "batch" || decision["execution_step_id"] != step["id"] || len(calls) != 1 || calls[0]["tool_id"] != "drawio:preview_drawio" {
			t.Fatal("model failed to resume just the preview step", decision)
		}
		args := obj(calls[0], "arguments")
		if args["file_id"] != file["id"] {
			t.Fatal("model changed the existing source file")
		}
		if problem := workflowSchemaProblem(obj(tools[0], "input_schema"), args); problem != "" {
			t.Fatal("model repeated invalid preview arguments", problem)
		}
	})
	call := workflowRecords(decision["calls"])[0]
	result := waitEditorTestRun(t, s, previewRun(t, s, turn, str(call, "tool_id"), obj(call, "arguments")))
	if result["status"] != "rendered" || !validUUID(str(result, "preview_id")) {
		t.Fatal("model call did not produce a real preview", result)
	}
	observations = append(observations, M{"tool_id": call["tool_id"], "status": "COMPLETED", "arguments": call["arguments"], "result": result, "execution_step_id": step["id"]})
	assertHeadlessDrawioPreview(t, s, str(turn, "session_id"))
	policyJob(t, s, func(q *request) {
		checks, verified := q.chatVerifyBatchAchievements(M{"execution_plan": plan, "observations": observations}, turn, M{"step_id": step["id"], "finish": M{"achievements": []string{str(step, "expected_result")}}})
		journeyArtifact(t, "preview-page-result", M{"preview": result, "checks": checks, "verified": verified, "resumed_step": step["id"], "recreated_diagram": false})
		if !verified {
			t.Fatal("actual preview did not satisfy the step", checks)
		}
	})
}
