//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"testing"
)

// Minimal replay of the reported failure: the model repairs only the rejected
// save call. No chat intent, task planning, diagram creation or preview restart.
func TestLiveContextSaveRepairsValidationTarget(t *testing.T) {
	s := livePackageServer(t, "mermaid")
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", "Сохрани смысловую модель учебной диаграммы", false)
	value := M{"diagram_type": "C4Context", "level": 1, "project": "Учебный проект", "elements": []M{{"id": "demo", "name": "Учебная система"}}, "relations": []M{}, "assumptions": []string{"Учебный пример"}, "source": "C4Context\n System(demo, \"Учебная система\")", "source_ref": "учебный-источник", "visual_class": "context"}
	failed := M{"title": "Учебная диаграмма", "value": value, "validate_tool_id": "core.chat_context.save"}
	var decision M
	policyJob(t, s, func(q *request) {
		tools := []M{}
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "core.chat_context.save" || tool["id"] == "mermaid:preview_mermaid" {
				tools = append(tools, tool)
			}
		}
		input := M{"pipeline_phase": "execution", "execution_step": M{"id": "create", "expected_result": "Смысловая модель сохранена без потери полей"}, "tools": tools, "user_request": "Исправь только отклонённый вызов core.chat_context.save и сохрани исходный объект value без изменений как смысловую модель. Создание диаграммы и предпросмотр не повторяй.", "observations": []M{{"tool_id": "core.chat_context.save", "arguments": failed, "status": "FAILED", "error": "Сохранение отклонено до записи; контракт core.chat_context.save: missing property value; additional properties elements, relations, diagram_type not allowed"}}}
		var err error
		decision, err = q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Reasoning: true, Prompt: chatPipelinePrompt("execution", input), Input: input})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "context-save-repair", M{"input": input, "decision": decision})
		var schema M
		check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal("invalid repaired decision", problem)
		}
	})
	calls := workflowRecords(decision["calls"])
	if decision["action"] != "batch" || len(calls) != 1 || calls[0]["tool_id"] != "core.chat_context.save" {
		t.Fatal("repair restarted unrelated work", decision)
	}
	args := obj(calls[0], "arguments")
	if args["validate_tool_id"] != nil || hash(args["value"]) != hash(value) {
		t.Fatal("model kept the wrong target, nested value again or lost data", args)
	}
	result := waitEditorTestRun(t, s, previewRun(t, s, turn, "core.chat_context.save", args))
	policyJob(t, s, func(q *request) {
		row := q.chatContextRecord(str(result, "id"), str(turn, "session_id"), false)
		if result["status"] != "saved" || hash(row["value"]) != hash(value) {
			t.Fatal("repaired call did not preserve the actual saved record")
		}
		journeyArtifact(t, "context-save-result", M{"status": result["status"], "value": row["value"], "preserved": true})
	})
}

func TestLiveContextSaveCapturedRequest(t *testing.T) {
	path := os.Getenv("LIVE_LLM_REPLAY_FILE")
	if path == "" {
		t.Fatal("set LIVE_LLM_REPLAY_FILE to the captured failed-step request")
	}
	var payload, input M
	check(json.Unmarshal(must(os.ReadFile(path)), &payload))
	messages := workflowRecords(payload["messages"])
	for _, message := range messages {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	policyJob(t, s, func(q *request) {
		for _, current := range q.toolCatalog() {
			if current["id"] != "core.chat_context.save" {
				continue
			}
			for _, tool := range workflowRecords(input["tools"]) {
				if tool["id"] == current["id"] {
					tool["instructions"] = current["instructions"]
					tool["input_schema"] = current["input_schema"]
				}
			}
		}
		for _, message := range messages {
			if message["role"] == "user" {
				message["content"] = must(llmUserContent(input))
			}
		}
		payload["messages"] = messages
		var full M
		check(json.Unmarshal(generationSchema("ChatStepPlan", input), &full))
		obj(obj(payload, "response_format"), "json_schema")["schema"] = grammarPropertyOrder(ollamaGrammarSchema((&chatModelReferences{}).schema(workflowJSON(full))))
		decision := replayCapturedLLM(t, q, payload)
		journeyArtifact(t, "captured-context-save-repair", M{"decision": decision, "execution_step": input["execution_step"]})
		if problem := workflowSchemaProblem(full, decision); problem != "" {
			t.Fatal("captured request still violated its save contract", problem)
		}
		saves := 0
		for _, call := range workflowRecords(decision["calls"]) {
			if call["tool_id"] != "core.chat_context.save" {
				continue
			}
			saves++
			args := obj(call, "arguments")
			if args["validate_tool_id"] == "core.chat_context.save" || len(obj(args, "value")) == 0 {
				t.Fatal("captured request repeated the reported failure")
			}
		}
		if saves == 0 {
			t.Fatal("captured request did not repair the save call", decision)
		}
	})
}
