package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func syntheticCoreContextReads() []M {
	id := "00000000-0000-4000-8000-000000000001"
	return []M{
		{"tool_id": "core.memory.search", "arguments": M{"query": "Учебный факт"}},
		{"tool_id": "core.memory.read", "arguments": M{"id": id}},
		{"tool_id": "core.chat_context.list", "arguments": M{}},
		{"tool_id": "core.chat_context.search", "arguments": M{"query": "Учебный источник"}},
		{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": 1, "path": "/items/0"}},
		{"tool_id": "core.chat_context.list_messages", "arguments": M{}},
		{"tool_id": "core.chat_context.read_message", "arguments": M{"request_id": id, "field": "query"}},
		{"tool_id": "core.chat_context.read_source", "arguments": M{"source_id": id}},
		{"tool_id": "core.chat_context.read_preview", "arguments": M{"preview_id": id}},
		{"tool_id": "core.context.refresh", "arguments": M{}},
		{"tool_id": "core.links.list", "arguments": M{"kind": "task", "id": id}},
		{"tool_id": "core.links.read", "arguments": M{"kind": "result", "id": id}},
		{"tool_id": "core.execution.result", "arguments": M{"run_id": id}},
	}
}

func TestChatContextPreparationCoreContractsAlwaysKnown(t *testing.T) {
	for _, phase := range []string{"planning", "execution", "assessment"} {
		for _, tools := range [][]M{nil, {{"id": "synthetic.unrelated"}}} {
			input := M{"pipeline_phase": phase, "tools": tools}
			prompt := chatPipelinePrompt(phase, input)
			name := "ChatStepPlan"
			if phase == "assessment" {
				name = "ChatStepFinal"
			}
			var schema M
			check(json.Unmarshal(generationSchema(name, input), &schema))
			for _, call := range syntheticCoreContextReads() {
				decision := M{"action": "prepare_context", "calls": []M{call}}
				if strings.HasPrefix(str(call, "tool_id"), "core.chat_context.") {
					if workflowValidateSchema(schema, decision) {
						t.Error("private context reader is callable by the model", phase, call["tool_id"])
					}
					continue
				}
				if !strings.Contains(prompt, str(call, "tool_id")) || !strings.Contains(prompt, "prepare_context") {
					t.Error("core reader missing from permanent instructions", phase, call["tool_id"])
				}
				if problem := workflowSchemaProblem(schema, decision); problem != "" {
					t.Error("core read requires tool discovery", phase, call["tool_id"], problem)
				}
			}
			for _, call := range []M{
				{"tool_id": "core.memory.read", "arguments": M{"query": "missing record ID"}},
				{"tool_id": "core.chat_context.read", "arguments": M{"run_id": "00000000-0000-4000-8000-000000000001"}},
				{"tool_id": "core.chat_context.read_message", "arguments": M{"id": "00000000-0000-4000-8000-000000000001"}},
				{"tool_id": "core.memory.save", "arguments": M{"content": "Unexpected write"}},
				{"tool_id": "core.chat_context.save", "arguments": M{"title": "Unexpected write", "value": M{}}},
				{"tool_id": "core.links.create", "arguments": M{"kind": "task", "id": "00000000-0000-4000-8000-000000000001", "target_kind": "result", "target_id": "00000000-0000-4000-8000-000000000002", "relation": "related"}},
				{"tool_id": "core.links.read", "arguments": M{"id": "00000000-0000-4000-8000-000000000001"}},
			} {
				if workflowValidateSchema(schema, M{"action": "prepare_context", "calls": []M{call}}) {
					t.Error("preparation accepts a write or another reader's arguments", phase, call["tool_id"])
				}
			}
		}
	}
}

func TestChatContextPreparationReadersSurviveCatalogReduction(t *testing.T) {
	components := append(memoryToolComponents(), chatContextToolComponents()...)
	components = append(components, peopleToolComponents()...)
	components = append(components, contextLinkComponents()...)
	catalog := []M{}
	for _, component := range components {
		catalog = append(catalog, M{"id": component["id"], "input_schema": component["parameters_schema"], "instructions": component["llm_instructions"]})
	}
	optional := M{"id": "synthetic.large_optional", "description": strings.Repeat("Optional unrelated tool. ", 12000)}
	catalog = append(catalog, optional)
	available := chatAvailableTools(catalog, nil, 16384)
	if chatCatalogTool(available, str(optional, "id")) != nil {
		t.Fatal("fixture did not reduce the tool catalog")
	}
	// Packing can remove an optional contract even when it was explicitly
	// included in the input. Core memory and context readers stay intact.
	input := M{"tools": append(available, optional), "user_request": "Учебное чтение"}
	packed, err := packChatInput(input, "Core reader contracts", json.RawMessage(`{}`), 16384, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if chatCatalogTool(workflowRecords(packed["tools"]), str(optional, "id")) != nil {
		t.Fatal("fixture did not exercise context packing")
	}
	for _, call := range syntheticCoreContextReads() {
		id := str(call, "tool_id")
		for _, tools := range [][]M{available, workflowRecords(packed["tools"])} {
			tool := chatCatalogTool(tools, id)
			if tool == nil || hash(tool["input_schema"]) != hash(chatCatalogTool(catalog, id)["input_schema"]) {
				t.Error("catalog reduction removed or changed a core read contract", id)
			}
		}
	}
}

func TestChatContextPreparationUsesScopedReadHandlers(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебное чтение контекста", false)
	other := chatContextFixture(t, s, "", "Другой учебный контекст", false)
	policyJob(t, s, func(q *request) {
		id := newID()
		q.chatStoreArtifact(original, id, "Synthetic object", M{"marker": "synthetic"})
		call := M{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": 1, "full": true}}
		value, problem := q.chatPrepareContextCall(call, original)
		if problem != "" || obj(value, "value")["marker"] != "synthetic" {
			t.Fatal("direct read lost original data", problem)
		}
		if _, problem := q.chatPrepareContextCall(call, other); problem == "" {
			t.Fatal("direct read crossed session boundary")
		}
		if _, problem := q.chatPrepareContextCall(M{"tool_id": "core.chat_context.save"}, original); problem == "" {
			t.Fatal("preparation allowed a write")
		}
		agent := M{}
		q.chatPrepareContext(M{"calls": []M{call}}, agent, original)
		if len(workflowRecords(agent["children"])) != 0 || len(workflowRecords(agent["context_preparation"])) != 1 {
			t.Fatal("direct read started a tool workflow or lost planner result")
		}
	})
}
