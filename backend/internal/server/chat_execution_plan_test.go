package server

import (
	"encoding/json"
	"testing"
)

func TestChatConfirmedStepsUsesAcceptedRevisions(t *testing.T) {
	read := M{"step_id": "read", "result": "Материал прочитан"}
	agent := M{
		"execution_plan_history": []M{
			{"steps": []M{{"id": "read", "title": "Прочитать материал"}}, "completed": []M{read}},
			{"steps": []M{{"id": "read", "title": "Прочитать материал"}, {"id": "try", "title": "Попытка проверки"}},
				"completed": []M{read, {"step_id": "try", "result": "Проверка не завершена", "verified": false}}},
		},
		"execution_plan": M{"steps": []M{{"id": "show", "title": "Показать результат"}}, "cursor": 0},
	}
	steps := chatConfirmedSteps(agent)
	if len(steps) != 1 || steps[0]["step_id"] != "read" || steps[0]["title"] != "Прочитать материал" || steps[0]["result"] != read["result"] {
		t.Fatalf("expected only the verified result from earlier plans, got %v", steps)
	}
}

func TestChatPlanWireSchemaRequiresAnExplicitExecutor(t *testing.T) {
	var schema M
	if err := json.Unmarshal(generationSchema("ChatStepPlan", M{"pipeline_phase": "planning"}), &schema); err != nil {
		t.Fatal(err)
	}
	for _, branch := range workflowRecords(schema["anyOf"]) {
		properties := obj(branch, "properties")
		if obj(properties, "action")["const"] != "plan" {
			continue
		}
		stepSchema := obj(obj(properties, "execution_plan"), "items")
		step := M{"id": "read", "title": "Прочитать состояние", "expected_result": "Состояние известно"}
		if workflowValidateSchema(stepSchema, step) {
			t.Fatal("missing executor was accepted")
		}
		step["agent"] = nil
		if !workflowValidateSchema(stepSchema, step) {
			t.Fatal("the parent must be a valid explicit executor")
		}
		step["agent"] = M{"tool_ids": []string{"core.links.read"}, "briefing": "Прочитать и сверить указанные материалы", "source_step_ids": []string{}, "source_run_ids": []string{}}
		if !workflowValidateSchema(stepSchema, step) {
			t.Fatal("the delegated executor must remain valid")
		}
		return
	}
	t.Fatal("planning branch is missing")
}

func TestChatPublishesExecutionContextFromCompletedPlan(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Учебный запрос", false)
	session := str(turn, "session_id")
	policyJob(t, s, func(q *request) {
		env := M{"original": turn, "context": M{"chat_answer": M{"answer": "Текст ответа отличается от протокола выполнения", "references": []M{}},
			"tool_agent": M{"understanding": M{"goal": "Продолжить документ"},
				"execution_plan_history": []M{{"steps": []M{{"id": "create", "title": "Создать исходник"}},
					"completed": []M{{"step_id": "create", "result": "Первая ревизия сохранена", "verified": true}}}},
				"execution_plan": M{"steps": []M{{"id": "verify", "title": "Проверить"}},
					"completed": []M{{"step_id": "verify", "result": "Проверена ревизия 3", "verified": true}, {"step_id": "failed", "result": "Не подтверждено", "verified": false}}}}}}
		if !q.workflowBackgroundNode(workflowNode{Type: "builtin.chat.save"}, env) {
			t.Fatal("completion hook did not run")
		}
	})
	next := chatContextFixture(t, s, session, "Продолжить", false)
	other := chatContextFixture(t, s, "", "Другой чат", false)
	policyJob(t, s, func(q *request) {
		state := q.chatExecutionContext(next)
		completed := workflowRecords(state["confirmed_steps"])
		if len(completed) != 2 || completed[1]["result"] != "Проверена ревизия 3" || state["goal"] != "Продолжить документ" {
			t.Fatalf("unexpected published context: %v", state)
		}
		if q.chatExecutionContext(other) != nil {
			t.Fatal("execution state crossed the session boundary")
		}
	})
}
