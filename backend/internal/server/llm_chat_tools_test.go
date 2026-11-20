package server

import (
	"encoding/json"
	"testing"
)

func TestOllamaNativeChatToolMessages(t *testing.T) {
	const toolID = "demo:lookup-value"
	const providerCallID = "call_fixture"
	name := chatToolWireName(toolID)
	input := M{"tools": []M{{"id": toolID}}, "observations": []M{{
		"native_call": M{"id": providerCallID, "name": name}, "call_id": "1-0",
		"arguments": M{"query": "sample"}, "status": "COMPLETED", "result": M{"value": 3},
		"timezone": "Europe/Moscow", "calendar_dates": []M{{"iso": "2026-11-05"}},
	}}}
	wire := newLLMChatTools(input, false)
	messages, err := wire.messages(input, "Synthetic request", false)
	if err != nil || len(messages) != 4 || messages[3]["tool_name"] != name || messages[3]["tool_call_id"] != nil {
		t.Fatal("expected Ollama tool-name result", messages, err)
	}
	replayed := workflowRecords(messages[2]["tool_calls"])[0]
	if str(obj(obj(replayed, "function"), "arguments"), "query") != "sample" {
		t.Fatal("Ollama arguments were not sent as an object")
	}
	var result M
	if err := json.Unmarshal([]byte(str(messages[3], "content")), &result); err != nil ||
		result["timezone"] != "Europe/Moscow" || len(workflowRecords(result["calendar_dates"])) != 1 {
		t.Fatal("Ollama tool result lost the configured timezone or display dates", result, err)
	}
	if err := wire.add(M{"tool_calls": []M{{"function": M{"name": name, "arguments": M{"query": "next"}}}}}); err != nil {
		t.Fatal("valid Ollama tool call was rejected", err)
	}
	calls := workflowRecords(wire.reply("", nil)["calls"])
	if len(calls) != 1 || calls[0]["tool_id"] != toolID || str(obj(calls[0], "arguments"), "query") != "next" {
		t.Fatal("Ollama call did not resolve to the catalog tool", calls)
	}
}

func TestNativeChatFinalAnswerUsesToolResultsAsData(t *testing.T) {
	input := M{"observations": []M{
		{"tool_id": "demo:lookup-value", "native_call": M{"id": "call_fixture", "name": "demo_lookup_value"},
			"arguments": M{"query": "sample"}, "status": "COMPLETED", "result": M{"value": 3}},
	}}
	wire := newLLMChatTools(input, true)
	messages, err := wire.messages(input, "Summarize the outcome", true)
	if err != nil || len(messages) != 2 || messages[1]["role"] != "user" {
		t.Fatal("the final answer request must not continue a tool-call transcript", messages, err)
	}
	var data M
	if err := json.Unmarshal([]byte(str(messages[1], "content")), &data); err != nil {
		t.Fatal(err)
	}
	rows := workflowRecords(data["observations"])
	if len(rows) != 1 || num(obj(rows[0], "result"), "value") != 3 {
		t.Fatal("the confirmed result was lost from the final request", rows)
	}
}

func TestNativeChatToolDeclaresReferenceRequirementsOnce(t *testing.T) {
	properties := M{"context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}, "source": M{"type": "object"}}
	for _, compatible := range []bool{true, false} {
		schema := toolObject(properties, "context_id")
		schema["anyOf"] = []M{{"required": []string{"context_id", "context_revision"}}}
		wire := newLLMChatTools(M{"tools": []M{{"id": "synthetic:inspect", "input_schema": schema}}}, compatible)
		parameters := obj(obj(wire.tools[0], "function"), "parameters")
		if parameters["anyOf"] != nil || schema["anyOf"] == nil ||
			workflowValidateSchema(parameters, M{"context_id": "ref_1"}) ||
			!workflowValidateSchema(parameters, M{"context_id": "ref_1", "context_revision": 2}) {
			t.Fatal("the native declaration should express both required fields at the root", parameters)
		}
		schema["anyOf"] = []M{{"required": []string{"context_id", "context_revision"}}, {"required": []string{"source"}}}
		wire = newLLMChatTools(M{"tools": []M{{"id": "synthetic:inspect", "input_schema": schema}}}, compatible)
		if alternatives := workflowRecords(obj(obj(wire.tools[0], "function"), "parameters")["anyOf"]); len(alternatives) != 2 {
			t.Fatal("genuinely different argument routes were lost")
		}
		delete(schema, "required")
		const toolID = "synthetic:inspect"
		wire = newLLMChatTools(M{"tools": []M{{"id": toolID, "input_schema": schema, "supports_context_reference": true}}}, compatible)
		if len(wire.tools) != 2 || len(workflowRecords(schema["anyOf"])) != 2 {
			t.Fatal("the native model should receive both input modes; the canonical schema stays intact")
		}
		for _, item := range wire.tools {
			tool := obj(item, "function")
			parameters := obj(tool, "parameters")
			name := str(tool, "name")
			arguments := M{"source": M{}}
			if name == chatToolWireName(toolID+":context") {
				arguments = M{"context_id": "ref_1", "context_revision": 2}
			}
			if wire.ids[name] != toolID || parameters["anyOf"] != nil || !workflowValidateSchema(parameters, arguments) || workflowValidateSchema(parameters, M{}) {
				t.Fatal("model-facing mode must require its arguments and dispatch to the canonical tool", tool)
			}
		}
	}
}
