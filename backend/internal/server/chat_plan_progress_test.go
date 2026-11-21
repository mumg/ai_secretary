package server

import (
	"os/exec"
	"testing"
)

func planEvent(kind string, details M) M { return M{"kind": kind, "details": details} }

func TestChatPlanProgressFollowsCursorAndRevisions(t *testing.T) {
	steps := func(ids ...string) []M {
		out := []M{}
		for _, id := range ids {
			out = append(out, M{"id": id, "title": "Учебный шаг " + id, "expected_result": "Готово"})
		}
		return out
	}
	states := func(progress M) []string {
		out := []string{}
		for _, step := range workflowRecords(progress["steps"]) {
			out = append(out, str(step, "state"))
		}
		return out
	}
	if chatPlanProgress(nil, "PROCESSING") != nil {
		t.Fatal("a request without a plan has no stepper")
	}
	events := []M{
		planEvent("execution_plan_created", M{"steps": steps("a", "b", "c"), "cursor": 0}),
		planEvent("execution_step_completed", M{"step_id": "a"}),
		planEvent("execution_step_completed", M{"step_id": "x"}),
	}
	progress := chatPlanProgress(events, "PROCESSING")
	if got := states(progress); len(got) != 3 || got[0] != "done" || got[1] != "current" || got[2] != "pending" || progress["result"] != "pending" {
		t.Fatal("unexpected running progress", progress)
	}
	// A revision without the completed prefix keeps the finished step.
	events = append(events, planEvent("execution_plan_revised", M{"steps": steps("d", "e"), "cursor": 0}))
	progress = chatPlanProgress(events, "PROCESSING")
	if got := states(progress); len(got) != 3 || got[0] != "done" || got[1] != "current" || num(progress, "total") != 3 {
		t.Fatal("completed step disappeared after revision", progress)
	}
	events = append(events, planEvent("execution_step_completed", M{"step_id": "d"}), planEvent("execution_step_completed", M{"step_id": "e"}))
	if progress = chatPlanProgress(events, "PROCESSING"); progress["result"] != "current" {
		t.Fatal("an exhausted plan is in the result assessment", progress)
	}
	events = append(events, planEvent("completed", M{"completion_status": "achieved"}))
	if progress = chatPlanProgress(events, "COMPLETED"); progress["result"] != "done" || num(progress, "completed") != 3 {
		t.Fatal("achieved request must finish the stepper", progress)
	}
	failed := chatPlanProgress(events[:3], "FAILED")
	if got := states(failed); got[1] != "failed" || failed["result"] != "stopped" {
		t.Fatal("failed request must mark its current step", failed)
	}
}

func TestChatPlanProgressShowsOnlyTheActiveAgent(t *testing.T) {
	events := []M{
		planEvent("execution_plan_created", M{"steps": []M{{"id": "create", "title": "Черновик"}, {"id": "slide_1", "title": "Агент 1", "kind": "agent"}, {"id": "slide_2", "title": "Агент 2"}}, "cursor": 1}),
		planEvent("agent_plan", M{"title": "Агент 1", "steps": []M{{"title": "Проверить", "state": "current"}}}),
	}
	active := obj(chatPlanProgress(events, "PROCESSING"), "active_agent")
	if active["title"] != "Агент 1" {
		t.Fatal("active agent plan missing", active)
	}
	events = append(events, planEvent("execution_step_completed", M{"step_id": "slide_1", "problem": "ошибка инспекции"}))
	progress := chatPlanProgress(events, "PROCESSING")
	if len(obj(progress, "active_agent")) != 0 {
		t.Fatal("completed agent is still active", progress)
	}
	steps := workflowRecords(progress["steps"])
	if steps[1]["state"] != "failed" || steps[1]["kind"] != "agent" || steps[2]["state"] != "current" {
		t.Fatal("agent outcomes did not advance the parent", steps)
	}
}

func TestSlideAgentsShowPagesOnlyInGallery(t *testing.T) {
	output, err := exec.Command("node", "--test", "--test-name-pattern=saved slide images appear once", "../../../platforms/web/tests/chat-previews.test.cjs").CombinedOutput()
	if err != nil {
		t.Fatalf("gallery regression: %v\n%s", err, output)
	}
}

func TestDelegatedContextStaysInsideAssignment(t *testing.T) {
	q := &request{workflowRun: M{"object_type": "chat", "object_id": newID(), "mode": "live"}}
	input := M{"assignment": "Сверить один объект", "evidence": []M{{"result": "Его данные"}}}
	call := AnalysisRequest{Purpose: "chat_agent_plan", Schema: "ChatAgentPlan", Prompt: chatAgentPlanningPrompt, Input: input, scopedAgent: true}
	call = q.chatPrepareCompaction(call, M{})
	wire, prompt, err := q.chatLLMInput(call, M{}, 1000)
	if err != nil || hash(wire) != hash(input) || prompt != chatAgentPlanningPrompt {
		t.Fatal("child request was hydrated from parent session", err)
	}
}
