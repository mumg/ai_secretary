package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func contextSaveTargetTools() []M {
	tools := []M{{"id": "synthetic:preview_diagram", "supports_context_reference": true, "input_schema": toolObject(M{"source": M{"type": "string"}, "width": M{"type": "integer", "minimum": 100}, "layout": toolObject(M{"width": M{"type": "integer"}}, "width")}, "source")}}
	tools = append(tools, M{"id": "core.synthetic_action", "input_schema": toolObject(M{"title": M{"type": "string"}}, "title")})
	for _, component := range chatContextToolComponents() {
		if component["id"] == "core.chat_context.save" {
			tools = append(tools, M{"id": component["id"], "input_schema": component["parameters_schema"]})
		}
	}
	return tools
}

func TestChatContextSaveGenerationDistinguishesDataAndToolArguments(t *testing.T) {
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "create"}, "tools": contextSaveTargetTools()}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	semantic := M{"diagram_type": "C4Context", "elements": []M{{"id": "demo", "name": "Учебная система"}}, "relations": []M{}}
	for _, tc := range []struct {
		name, target string
		value        M
		valid        bool
	}{
		{"semantic-data", "", semantic, true},
		{"self-validation", "core.chat_context.save", semantic, false},
		{"invented-target", ":preview_diagram", semantic, false},
		{"domain-model-as-plugin-arguments", "synthetic:preview_diagram", semantic, false},
		{"prepared-plugin-arguments", "synthetic:preview_diagram", M{"source": "flowchart LR\n A-->B", "width": 800}, true},
		{"prepared-core-arguments", "core.synthetic_action", M{"title": "Учебное действие"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := M{"title": "Учебная диаграмма", "value": tc.value}
			if tc.target != "" {
				args["validate_tool_id"] = tc.target
			}
			decision := M{"action": "batch", "execution_step_id": "create", "calls": []M{{"tool_id": "core.chat_context.save", "arguments": args}}, "finish": M{"action": "verify", "achievements": []string{"Рабочие данные сохранены"}}}
			if workflowValidateSchema(schema, decision) != tc.valid {
				t.Fatalf("save target and value are inconsistent (want valid=%v)", tc.valid)
			}
		})
	}
}

func TestChatContextSaveTargetSchemaPreservesPartialUpdates(t *testing.T) {
	tools := contextSaveTargetTools()
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "create"}, "tools": tools}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	args := M{"id": "00000000-0000-4000-8000-000000000011", "revision": 1, "path": "/layout", "value": M{"width": 800}, "validate_tool_id": "synthetic:preview_diagram"}
	decision := M{"action": "batch", "execution_step_id": "create", "calls": []M{{"tool_id": "core.chat_context.save", "arguments": args}}, "finish": M{"action": "verify", "achievements": []string{"Часть объекта изменена"}}}
	if !workflowValidateSchema(schema, decision) {
		t.Fatal("partial update was incorrectly required to contain full source")
	}
	delete(args, "id")
	if workflowValidateSchema(schema, decision) {
		t.Fatal("new record bypassed full target contract through path")
	}
}

func TestChatContextSaveTargetSchemaRejectsReferenceValues(t *testing.T) {
	target := toolObject(M{"source": M{"type": "string"}, "context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}})
	target["anyOf"] = []M{{"required": []string{"source"}}, {"required": []string{"context_id", "context_revision"}}}
	boundary := chatSavedToolValueSchema(target)
	if !workflowValidateSchema(boundary, M{"source": "flowchart LR\n A-->B"}) {
		t.Fatal("inline body was lost")
	}
	if workflowValidateSchema(boundary, M{"context_id": "other", "context_revision": 1}) {
		t.Fatal("a reference was accepted as saved inline content")
	}
}

func TestChatContextSaveRejectsSelfValidationBeforeWriting(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Сохрани учебную смысловую модель", false)
	args := M{"title": "Учебная модель", "value": M{"elements": []M{{"id": "demo"}}, "relations": []M{}}, "validate_tool_id": "core.chat_context.save"}
	run := previewRun(t, s, turn, "core.chat_context.save", args)
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" {
			t.Fatal("self-validation was accepted")
		}
		if num(q.one("SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1", turn["session_id"]), "n") != 0 {
			t.Fatal("rejected record was written")
		}
		errors := q.wfRows("SELECT error FROM wf_steps WHERE run_id=$1 AND error<>''", run)
		if len(errors) != 1 || !strings.Contains(str(errors[0], "error"), "внешний контракт") {
			t.Fatal("self-validation diagnosis is misleading", errors)
		}
		before := num(q.wfOne("SELECT count(*) AS n FROM wf_runs"), "n")
		frame, problem := q.chatStartTool(M{"tool_id": "core.chat_context.save", "arguments": args}, M{"original": turn, "context": M{}}, M{}, M{}, nil, "self_validation_preflight", turn, true)
		if frame != nil || !strings.Contains(problem, "validate_tool_id") || before != num(q.wfOne("SELECT count(*) AS n FROM wf_runs"), "n") {
			t.Fatal("planner dispatched self-validation instead of correcting it", problem)
		}
	})
}

func TestChatContextSaveValidatesMergedPartialRecord(t *testing.T) {
	s, _, session, turn := previewFixture(t, 1)
	value := M{"filename": "demo.pptx", "slides": []M{{"id": "one"}}, "theme": M{"font": "Initial"}}
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value, "validate_tool_id": "synthetic_tools:create"})
	result := waitEditorTestRun(t, s, previewRun(t, s, turn, "core.chat_context.save", M{"id": saved["id"], "revision": saved["revision"], "path": "/theme", "value": M{"font": "Updated"}, "validate_tool_id": "synthetic_tools:create"}))
	policyJob(t, s, func(q *request) {
		row := q.chatContextRecord(str(saved, "id"), session, false)
		if result["status"] != "saved" || num(row, "revision") != 2 || obj(obj(row, "value"), "theme")["font"] != "Updated" || hash(obj(row, "value")["slides"]) != hash(value["slides"]) {
			t.Fatal("valid partial update lost the prospective complete record", row)
		}
	})
}
