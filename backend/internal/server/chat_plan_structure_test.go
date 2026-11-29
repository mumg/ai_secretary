package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

func chatPlanParentStep(id, title string) M {
	return M{"id": id, "title": title, "expected_result": "Результат подтверждён чтением", "agent": nil}
}

// A parent step of a plan that delegates nothing names its single call.
func chatPlanCallStep(id, title string) M {
	step := chatPlanParentStep(id, title)
	step["tool_id"] = "core." + strings.ReplaceAll(id, "-", "_")
	return step
}

func chatPlanAgentStep(id, title string, slide int) M {
	return M{"id": id, "title": title, "expected_result": "Слайд прошёл проверку",
		"agent": M{"tool_ids": []string{"office:inspect_presentation_slide"}, "briefing": "Только этот слайд", "source_step_ids": []string{"create_draft"}, "source_run_ids": []string{},
			"argument_bindings": []M{{"argument": "resource_id", "source_step_id": "create_draft", "result_field": "resource_id"}, {"argument": "slide_number", "value": slide}}}}
}

func chatPlanSlideRow(parent bool, count int) []M {
	steps := []M{chatPlanParentStep("create_draft", "Создать черновик из слайдов")}
	for slide := 1; slide <= count; slide++ {
		title := "Проверить слайд " + strconv.Itoa(slide)
		if parent {
			steps = append(steps, chatPlanParentStep("inspect_slide_"+strconv.Itoa(slide), title))
		} else {
			steps = append(steps, chatPlanAgentStep("inspect_slide_"+strconv.Itoa(slide), title, slide))
		}
	}
	return append(steps, chatPlanParentStep("show_preview", "Показать презентацию"))
}

// A method lists one actor's loop over the objects. The accepted plan must
// carry one agent per object; a row of parent steps is returned to the model
// with the rule it broke.
func TestChatPlanRejectsParentRowPerObject(t *testing.T) {
	for _, tc := range []struct {
		name     string
		steps    []M
		rejected []string
	}{
		{"ten parent steps for ten slides", chatPlanSlideRow(true, 10), []string{"inspect_slide_1", "inspect_slide_10"}},
		{"two slides", chatPlanSlideRow(true, 2), []string{"inspect_slide_1", "inspect_slide_2"}},
		{"objects named in the title only", []M{chatPlanParentStep("stack_1", "Собрать техстек «Лазури»"), chatPlanParentStep("stack_2", "Собрать техстек «Гранита»")}, []string{"stack_1", "stack_2"}},
		{"three differently worded steps", []M{chatPlanParentStep("read_1", "Прочитать протокол"), chatPlanParentStep("read_2", "Запросить статус задачи"), chatPlanParentStep("read_3", "Сверить переписку")}, []string{"read_1", "read_3"}},
		{"unrelated steps with lazy identifiers", []M{chatPlanCallStep("step_1", "Создать черновик"), chatPlanCallStep("step_2", "Показать презентацию")}, nil},
		{"one agent per slide", chatPlanSlideRow(false, 10), nil},
		{"a single numbered step", []M{chatPlanCallStep("create_draft", "Создать черновик"), chatPlanCallStep("inspect_slide_1", "Проверить слайд 1"), chatPlanCallStep("show_preview", "Показать презентацию")}, nil},
		{"different actions numbered in sequence", []M{chatPlanCallStep("phase_1_collect", "Собрать данные"), chatPlanCallStep("phase_2_show", "Показать результат"), chatPlanCallStep("phase_3_save", "Сохранить файл")}, nil},
	} {
		problem := chatPlanParentRowProblem(tc.steps)
		state, acceptProblem := chatExecutionPlanCandidate(M{"execution_plan": tc.steps}, M{})
		if len(tc.rejected) == 0 {
			if problem != "" || acceptProblem != "" || len(state) == 0 {
				t.Errorf("%s: plan rejected: %v / %v", tc.name, problem, acceptProblem)
			}
			continue
		}
		if problem == "" || acceptProblem != problem || len(state) != 0 {
			t.Errorf("%s: parent row accepted: %v / %v", tc.name, problem, acceptProblem)
			continue
		}
		for _, id := range tc.rejected {
			if !strings.Contains(problem, id) {
				t.Errorf("%s: the model is not told about %s: %s", tc.name, id, problem)
			}
		}
		for _, rule := range []string{"agent=null", "tool_ids", "source_step_ids", "argument_bindings"} {
			if !strings.Contains(problem, rule) {
				t.Errorf("%s: the correction does not name %s", tc.name, rule)
			}
		}
	}
	if problem := chatPlanParentRowProblem([]M{chatPlanParentStep("read_1", "Прочитать протокол"), chatPlanParentStep("read_2", "Запросить статус задачи"), chatPlanParentStep("read_3", "Сверить переписку")}); !strings.HasPrefix(problem, "правило исполнителей нарушено: шаги read_1, read_2, read_3 ") {
		t.Errorf("the row is not reported in plan order: %s", problem)
	}
}

// An in-flight plan is re-emitted unchanged; that acknowledgement is not a new
// plan and keeps the accepted state.
func TestChatPlanKeepsAcknowledgedLegacyPlan(t *testing.T) {
	steps := chatPlanSlideRow(true, 3)
	accepted := M{"execution_plan": M{"steps": steps, "cursor": 1, "generation": 1}}
	state, problem := chatExecutionPlanCandidate(M{"execution_plan": steps}, accepted)
	if problem != "" || hash(state["steps"]) != hash(steps) {
		t.Fatalf("unchanged acknowledgement rejected: %v", problem)
	}
	revised, problem := chatExecutionPlanCandidate(M{"execution_plan": chatPlanSlideRow(true, 4), "replan_reason": "После проверки уточнить оставшиеся действия"}, accepted)
	if problem == "" || len(revised) != 0 {
		t.Fatalf("a revised plan with a parent row was accepted: %v", problem)
	}
	scoped, problem := chatExecutionPlanCandidate(M{"execution_plan": chatPlanSlideRow(false, 3), "replan_reason": "После проверки уточнить оставшиеся действия"}, accepted)
	if problem != "" || len(scoped) == 0 || len(workflowRecords(scoped["steps"])) != 5 {
		t.Fatalf("a revised plan with one agent per slide was rejected: %v", problem)
	}
}

// Reasoning selects the executors of a plan; a recovered plan decision keeps
// it. Batches, agents and text-only final rounds recover without reasoning.
func TestLLMPlanShapingDecision(t *testing.T) {
	for _, tc := range []struct {
		name    string
		call    AnalysisRequest
		shaping bool
	}{
		{"initial plan", AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "planning"}}, true},
		{"replanning", AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "planning", "replan_request": M{"reason": "new data"}}}, true},
		{"assessment may re-plan", AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatStepFinal", Input: M{"pipeline_phase": "assessment"}}, true},
		{"plain map input", AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Input: map[string]any{"pipeline_phase": "planning"}}, true},
		{"execution batch", AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "execution", "execution_step": M{"id": "create_draft"}}}, false},
		{"delegated agent", AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_plan", Schema: "ChatAgentPlan", Input: M{"pipeline_phase": "planning"}}, false},
		{"text-only final round", AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatStepFinal", Input: M{"pipeline_phase": "assessment"}, chatFinalOnly: true}, false},
		{"intent", AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", Input: M{"pipeline_phase": "planning"}}, false},
	} {
		if got := llmPlanShapingDecision(tc.call); got != tc.shaping {
			t.Errorf("%s: plan-shaping = %v, want %v", tc.name, got, tc.shaping)
		}
	}
}

// A plan that a recovery produced without reasoning is generated again with
// it. A skill read or a batch answers as before, and a model that refused
// reasoning is not asked again.
func TestLLMRegeneratePlanWithReasoning(t *testing.T) {
	plan := AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "planning"}}
	batch := AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "execution", "execution_step": M{"id": "create_draft"}}}
	recovered := M{"thinking_effective": false}
	for _, tc := range []struct {
		name       string
		call       AnalysisRequest
		answer     M
		hadReason  bool
		cfg        M
		regenerate bool
	}{
		{"plan from a reasoning-less recovery", plan, M{"action": "plan", "execution_plan": []M{}}, true, recovered, true},
		{"skill read from a reasoning-less recovery", plan, M{"action": "prepare_skills"}, true, recovered, false},
		{"batch from a reasoning-less recovery", batch, M{"action": "batch"}, true, recovered, false},
		{"answer of a decision that kept reasoning", plan, M{"action": "plan"}, true, M{"thinking_effective": true}, false},
		{"model that reasons by setting only", plan, M{"action": "plan"}, false, recovered, false},
		{"model that refused reasoning fields", plan, M{"action": "plan"}, true, M{"thinking_effective": false, "reasoning_fields": float64(2)}, false},
	} {
		if got := llmRegeneratePlanWithReasoning(tc.call, tc.answer, tc.hadReason, tc.cfg); got != tc.regenerate {
			t.Errorf("%s: regenerate = %v, want %v", tc.name, got, tc.regenerate)
		}
	}
}

// A plan that delegates nothing leaves each step one declared call. A plan
// with an agent may keep its parent steps undeclared, as before.
func TestChatPlanWithoutDelegationNamesItsCalls(t *testing.T) {
	show := func(tool string) M {
		return M{"id": "show_deck", "title": "Показать готовую презентацию", "expected_result": "Презентация показана", "agent": nil, "tool_id": tool}
	}
	for _, tc := range []struct {
		name     string
		steps    []M
		rejected bool
	}{
		{"one step names its call", []M{show("office:preview_presentation")}, false},
		{"one step alone is a plain request", []M{show("")}, false},
		{"general steps without calls", []M{chatPlanParentStep("attach_files", "Прикрепить файлы"), chatPlanParentStep("transition", "Перевести задачу")}, true},
		{"general steps name their calls", []M{chatPlanCallStep("attach_files", "Прикрепить файлы"), chatPlanCallStep("transition", "Перевести задачу")}, false},
		{"mixed plan keeps undeclared parents", chatPlanSlideRow(false, 3), false},
	} {
		problem := chatPlanParentCallsProblem(tc.steps)
		_, acceptProblem := chatExecutionPlanCandidate(M{"execution_plan": tc.steps}, M{})
		if tc.rejected && (problem == "" || acceptProblem != problem) {
			t.Errorf("%s: accepted: %v / %v", tc.name, problem, acceptProblem)
		}
		if !tc.rejected && (problem != "" || acceptProblem != "") {
			t.Errorf("%s: rejected: %v / %v", tc.name, problem, acceptProblem)
		}
	}
	if problem := chatPlanParentCallsProblem([]M{chatPlanParentStep("attach_files", "Прикрепить файлы"), chatPlanParentStep("transition", "Перевести задачу")}); !strings.Contains(problem, "attach_files") || !strings.Contains(problem, "transition") || !strings.Contains(problem, "tool_id") {
		t.Errorf("the model is not told how to name the call: %s", problem)
	}
}

func TestChatDeclaredCallIsAvailable(t *testing.T) {
	catalog := []M{{"id": "office:preview_presentation"}, {"id": "office:create_presentation"}}
	steps := []M{{"id": "show", "title": "Показать", "expected_result": "Показано", "agent": nil, "tool_id": "office:preview_presentation"}}
	if problem := chatCatalogParentCallsProblem(steps, catalog); problem != "" {
		t.Fatalf("available call rejected: %s", problem)
	}
	steps[0]["tool_id"] = "office:missing_tool"
	if problem := chatCatalogParentCallsProblem(steps, catalog); problem == "" || !strings.Contains(problem, "office:missing_tool") {
		t.Fatalf("missing call accepted: %s", problem)
	}
	agent := chatPlanAgentStep("slide_1", "Слайд 1", 1)
	agent["tool_id"] = "office:missing_tool"
	if problem := chatCatalogParentCallsProblem([]M{agent}, catalog); problem != "" {
		t.Fatalf("an agent step is not a declared call: %s", problem)
	}
}

func TestChatDeclaredCallExcess(t *testing.T) {
	catalog := []M{
		{"id": "office:preview_presentation", "side_effects": true},
		{"id": "office:inspect_presentation_slide"},
		{"id": "core.review"},
		{"id": "mcp:00000000-0000-4000-8000-000000000001:abc", "side_effects": false},
	}
	step := M{"id": "show", "title": "Показать", "tool_id": "office:preview_presentation"}
	for _, calls := range [][]M{
		{{"tool_id": "office:preview_presentation"}},
		{{"tool_id": "office:preview_presentation"}, {"tool_id": "core.review"}},
		{{"tool_id": "office:inspect_presentation_slide"}, {"tool_id": "office:preview_presentation"}},
	} {
		if excess := chatDeclaredCallExcess(step, calls, catalog, nil); excess != "" {
			t.Fatalf("a read or a question before the declared call is an excess: %s", excess)
		}
	}
	for _, calls := range [][]M{
		{{"tool_id": "office:inspect_presentation_slide"}, {"tool_id": "mcp:00000000-0000-4000-8000-000000000001:abc"}},
		{{"tool_id": "core.review"}, {"tool_id": "office:preview_presentation"}, {"tool_id": "office:preview_presentation"}},
	} {
		// A second changing call is the same tool: not an excess by itself.
		if excess := chatDeclaredCallExcess(step, calls, catalog, nil); excess != "" && excess != "mcp:00000000-0000-4000-8000-000000000001:abc" {
			t.Fatalf("an unexpected excess: %s", excess)
		}
	}
	if excess := chatDeclaredCallExcess(step, []M{{"tool_id": "mcp:00000000-0000-4000-8000-000000000001:abc"}}, catalog, nil); excess != "mcp:00000000-0000-4000-8000-000000000001:abc" {
		t.Fatalf("another changing call of the step is not reported: %s", excess)
	}
	if excess := chatDeclaredCallExcess(M{"id": "show", "title": "Показать"}, []M{{"tool_id": "office:inspect_presentation_slide"}}, catalog, nil); excess != "" {
		t.Fatalf("an undeclared step is not checked here: %s", excess)
	}
	if excess := chatDeclaredCallExcess(chatPlanAgentStep("slide_1", "Слайд 1", 1), []M{{"tool_id": "office:inspect_presentation_slide"}}, catalog, nil); excess != "" {
		t.Fatalf("an agent step is not checked here: %s", excess)
	}
}

// Stable inputs of a scoped assignment follow from its contracts: the number
// of the step becomes slide_number, the draft call supplies resource_id.
func TestChatCompleteAgentBindings(t *testing.T) {
	var catalog []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		tool["id"] = "office:" + str(tool, "id")
	}
	create := "office:create_presentation"
	draft := func(declared bool) M {
		step := chatPlanParentStep("create_draft", "Создать черновик")
		if declared {
			step["tool_id"] = create
		}
		return step
	}
	scoped := func(id string, bindings []M) M {
		step := chatPlanAgentStep(id, "Проверить слайд", 1)
		step["agent"].(M)["argument_bindings"] = bindings
		return step
	}
	for _, tc := range []struct {
		name  string
		steps []M
		want  map[string]any
	}{
		{"number and source completed", []M{draft(true), scoped("inspect_slide_3", []M{})}, map[string]any{"slide_number": float64(3), "resource_id": "create_draft"}},
		{"no source call declared", []M{draft(false), scoped("inspect_slide_3", []M{})}, map[string]any{"slide_number": float64(3)}},
		{"no number in the step", []M{draft(true), scoped("verify_slides", []M{})}, map[string]any{"resource_id": "create_draft"}},
		{"the model's bindings are kept", []M{draft(true), scoped("inspect_slide_3", []M{{"argument": "slide_number", "value": 7}})}, map[string]any{"slide_number": float64(7), "resource_id": "create_draft"}},
		{"a number that is not the slide", []M{draft(true), scoped("third_review", []M{})}, map[string]any{"resource_id": "create_draft"}},
	} {
		steps := chatCompleteAgentBindings(tc.steps, catalog)
		bindings := workflowRecords(obj(steps[len(steps)-1], "agent")["argument_bindings"])
		got := map[string]any{}
		for _, binding := range bindings {
			if value := binding["value"]; value != nil {
				got[str(binding, "argument")] = value
			} else {
				got[str(binding, "argument")] = str(binding, "source_step_id")
			}
		}
		same := len(got) == len(tc.want)
		for name, want := range tc.want {
			same = same && got[name] == want
		}
		if !same {
			t.Errorf("%s: bindings %v, want %v", tc.name, got, tc.want)
		}
		for _, name := range []string{"inspect_presentation_slide", "get_presentation_slide", "put_presentation_slide"} {
			if tool := chatCatalogTool(catalog, "office:"+name); tool == nil || !chatIntegerToolArgument([]M{tool}, "slide_number") {
				t.Fatalf("office contract changed: %s", name)
			}
		}
	}
}

// A method that states its order for the planner is read as that statement in
// a planning decision. Its manuals stay with the steps that carry out the work.
func TestChatPlanningSkillView(t *testing.T) {
	full := "# Презентации\n1. Создай черновик. 2. Проверь по одному каждый слайд. Подробности оформления."
	skills := []M{
		{"id": "deck", "status": "active", "digest": "d1", "instructions": full, "tool_ids": []string{"office:create_presentation"}},
		{"id": "plain", "status": "active", "digest": "d2", "instructions": "# Другой навык\nПолный текст без описания для планирования.", "tool_ids": []string{}},
		{"id": "gone", "status": "unavailable"},
	}
	resources := []M{
		{"file_id": "f1", "skill_id": "deck", "status": "loaded", "result": M{"path": "references/quick-start.md", "size_bytes": float64(24611), "text": "Длинное руководство", "next_offset": nil}},
		{"file_id": "f2", "skill_id": "plain", "status": "loaded", "result": M{"path": "references/style.md", "size_bytes": float64(10), "text": "Короткий текст"}},
	}
	brief := "1. Создай черновик. 2. Отдельный агент на каждый слайд."
	views, entries := chatPlanningSkillView(skills, resources, func(id, digest string) string {
		if id == "deck" && digest == "d1" {
			return brief
		}
		return ""
	})
	if str(views[0], "instructions") != brief || !strings.Contains(str(views[0], "instructions_omitted"), "шагах выполнения") || len(stringsArray(views[0]["tool_ids"])) != 1 {
		t.Fatalf("the briefed method is not shown by its statement: %v", views[0])
	}
	if _, omitted := views[1]["instructions_omitted"]; str(views[1], "instructions") != "# Другой навык\nПолный текст без описания для планирования." || omitted {
		t.Fatalf("a method without a statement changed: %v", views[1])
	}
	if str(views[2], "status") != "unavailable" {
		t.Fatalf("an unavailable method changed: %v", views[2])
	}
	if str(skills[0], "instructions") != full {
		t.Fatal("the stored view of the method was modified")
	}
	if str(obj(entries[0], "result"), "text") != "" || str(obj(entries[0], "result"), "text_omitted") == "" || str(obj(entries[0], "result"), "path") != "references/quick-start.md" {
		t.Fatalf("the manual of a briefed method is still read in planning: %v", entries[0])
	}
	if str(obj(entries[1], "result"), "text") != "Короткий текст" {
		t.Fatalf("a resource of another method changed: %v", entries[1])
	}
}

// An installed method that states its order for planning: the planner reads
// the statement, the executing steps keep the method and its manual.
func TestPlanningReadsMethodBriefInsteadOfFullText(t *testing.T) {
	s := testServer(t)
	const manualPath = "references/quick-start.md"
	full := "# Учебная методика\n## Подробности\nМного правил оформления и проверки каждого слайда."
	brief := "1. Создать черновик. 2. Отдельный агент на каждый слайд."
	markdown := "---\nname: synthetic-deck\ndescription: Synthetic deck method\nmetadata:\n  version: \"1.0.0\"\n  secretary:\n    plan_brief: >-\n      " + brief + "\n---\n" + full + "\n"
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte(markdown), manualPath: []byte("Длинное руководство со всеми подробностями оформления.")}), "", 201)
	turn := chatContextFixture(t, s, "", "Оформи материал в презентацию из десяти слайдов и покажи.", false)
	artifactTestJob(t, s, func(q *request) {
		state := M{}
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-deck"}}, state, turn)
		if problem != "" {
			t.Fatal(problem)
		}
		chatRememberSkill(state, loaded)
		active := q.chatActiveSkills(state)
		if len(active) != 1 || str(active[0], "status") != "active" || strings.TrimSpace(str(active[0], "instructions")) != full {
			t.Fatalf("the installed method is not active: %v", active)
		}
		if active[0]["plan_brief"] != nil {
			t.Fatalf("the statement leaks into every view of the method: %v", active[0])
		}
		if got := q.chatPlanningBrief(str(active[0], "id"), str(active[0], "digest")); got != brief {
			t.Fatalf("planning brief = %q, want %q", got, brief)
		}
		var manualID string
		for _, file := range workflowRecords(loaded["files"]) {
			if str(file, "path") == manualPath {
				manualID = str(file, "id")
				break
			}
		}
		if manualID == "" {
			t.Fatalf("the installed method does not list %s", manualPath)
		}
		if _, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read_file", "arguments": M{"file_id": manualID, "limit": 16000}}, state, turn); problem != "" {
			t.Fatal(problem)
		}
		resources := q.chatSkillResourceContext(state["skill_resource_refs"], active)
		if !strings.Contains(str(obj(resources[0], "result"), "text"), "подробностями") {
			t.Fatalf("the manual is not read for the executing steps: %v", resources)
		}
		skills, entries := chatPlanningSkillView(active, resources, q.chatPlanningBrief)
		if str(skills[0], "instructions") != brief || str(obj(entries[0], "result"), "text") != "" {
			t.Fatalf("planning still reads the whole method: %v %v", skills[0], entries[0])
		}
	})
}

// Reading that repeats or exhausts its rounds is closed: the next decision
// cannot prepare any more and is taken with the data at hand. The request is
// not paused.
func TestRepeatedPreparationIsClosedInsteadOfPausing(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Что известно об учебном пилоте?", false)
	artifactTestJob(t, s, func(q *request) {
		agent := M{}
		refresh := M{"action": "prepare_context", "calls": []M{{"tool_id": "core.context.refresh", "arguments": M{}}}}
		for range 2 {
			q.chatPrepareContext(refresh, agent, turn)
			chatPreparationRound(agent)
		}
		if str(agent, "preparation_closed") == "" || str(q.one("SELECT control_state FROM chat_requests WHERE id=$1", turn["id"]), "control_state") == "PAUSED" {
			t.Fatalf("repeated reading is not closed: %v", agent["preparation_closed"])
		}
		for _, name := range []string{"ChatStepPlan", "ChatStepFinal"} {
			var wire M
			check(json.Unmarshal(generationSchema(name, M{"pipeline_phase": "planning", "preparation_closed": agent["preparation_closed"]}), &wire))
			for _, branch := range workflowRecords(wire["anyOf"]) {
				if action := str(obj(obj(branch, "properties"), "action"), "const"); action == "prepare_context" || action == "prepare_skills" {
					t.Fatalf("%s still offers %s after preparation was closed", name, action)
				}
			}
		}
		fresh := M{}
		for round := 1; round < chatPreparationRoundLimit; round++ {
			chatPreparationRound(fresh)
		}
		if _, closed := fresh["preparation_closed"]; closed {
			t.Fatal("preparation closed before its limit")
		}
		chatPreparationRound(fresh)
		if _, closed := fresh["preparation_closed"]; !closed {
			t.Fatal("preparation is not closed at its limit")
		}
		if !strings.Contains(chatPipelinePrompt("planning", M{"preparation_closed": "причина"}), "недоступно") {
			t.Fatal("the closed preparation is not announced to the model")
		}
	})
}

// A step several assignments depend on is the parent's shared step. Written
// as a single-tool agent without bound inputs, it is returned to the parent
// with that call declared; its dependants then receive the call's result.
func chatPlanDeckFixture() []M {
	var deck []M
	for i, id := range []string{"create_draft", "check_slide_1", "check_slide_2", "check_slide_3", "preview"} {
		step := chatPlanParentStep(id, "Шаг")
		switch {
		case i == 0:
			step["agent"] = M{"tool_ids": []string{"office:create_presentation"}, "briefing": "Создать черновик из трёх слайдов", "source_step_ids": []string{}, "source_run_ids": []string{}}
		case i < 4:
			step["agent"] = M{"tool_ids": []string{"office:inspect_presentation_slide"}, "briefing": "Проверить слайд", "source_step_ids": []string{"create_draft"}, "source_run_ids": []string{}}
		default:
			step["tool_id"] = "office:preview_presentation"
		}
		deck = append(deck, step)
	}
	return deck
}

// A step several assignments depend on is the parent's shared step. Written
// as a single-tool agent without bound inputs, it is returned to the parent
// with that call declared; its dependants then receive the call's result.
func TestChatSharedStepsAreParents(t *testing.T) {
	catalog := []M{
		{"id": "office:create_presentation", "input_schema": M{"type": "object", "properties": M{"slides": M{"type": "array"}}, "required": []string{"slides"}}, "output_schema": M{"type": "object", "properties": M{"resource_id": M{"type": "string"}}}},
		{"id": "office:inspect_presentation_slide", "input_schema": M{"type": "object", "properties": M{"resource_id": M{"type": "string"}, "slide_number": M{"type": "integer"}}, "required": []string{"resource_id", "slide_number"}}},
	}
	steps := chatCompleteAgentBindings(chatSharedStepsAreParents(chatPlanDeckFixture()), catalog)
	if len(obj(steps[0], "agent")) != 0 || str(steps[0], "tool_id") != "office:create_presentation" || !strings.Contains(str(steps[0], "expected_result"), "Создать черновик из трёх слайдов") {
		t.Fatalf("the shared draft step is still an assignment: %v", steps[0])
	}
	for i := 1; i < 4; i++ {
		bindings := workflowRecords(obj(steps[i], "agent")["argument_bindings"])
		if len(bindings) != 2 || str(bindings[0], "argument") != "slide_number" || num(bindings[0], "value") != float64(i) || str(bindings[1], "argument") != "resource_id" || str(bindings[1], "source_step_id") != "create_draft" {
			t.Fatalf("assignment %d did not receive the shared call's result: %v", i, bindings)
		}
	}
	// One dependant is a private input: the assignment is kept.
	private := chatPlanDeckFixture()
	for _, index := range []int{2, 3} {
		obj(private[index], "agent")["source_step_ids"] = []string{}
	}
	steps = chatSharedStepsAreParents(private)
	if len(obj(steps[0], "agent")) == 0 {
		t.Fatal("a step with a single dependant was taken from its assignment")
	}
	// Bound inputs make it an assignment whatever the number of dependants.
	bound := chatPlanDeckFixture()
	obj(bound[0], "agent")["argument_bindings"] = []M{{"argument": "theme", "value": "brand"}}
	steps = chatSharedStepsAreParents(bound)
	if len(obj(steps[0], "agent")) == 0 {
		t.Fatal("an assignment with bound inputs was taken over")
	}
}

// One assignment serves one object. A tool that needs the object's number
// gets it as a bound argument, or the assignment declares fan_out and the
// core writes one assignment per object with the number bound.
func TestChatPlanIndexAssignmentProblem(t *testing.T) {
	var catalog []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		tool["id"] = "office:" + str(tool, "id")
	}
	scoped := func(id, title, briefing string, bindings []M, fan M) M {
		step := chatPlanAgentStep(id, title, 1)
		definition := step["agent"].(M)
		definition["briefing"], definition["argument_bindings"] = briefing, bindings
		if fan != nil {
			definition["fan_out"] = fan
		}
		return step
	}
	anyObject := scoped("inspect_slides", "Проверить и исправить слайды", "Проверить слайды черновика", nil, nil)
	oneObject := scoped("move_caption", "Перенести подпись", "На слайде 1 перенеси подпись", nil, nil)
	oneBound := scoped("move_caption", "Перенести подпись", "На первом слайде перенеси подпись", []M{{"argument": "slide_number", "value": 1}}, nil)
	// The revision is read by the assignment after the draft exists.
	revision := scoped("save_deck", "Сохранить презентацию", "", nil, nil)
	revision["agent"].(M)["tool_ids"] = []string{"office:save_presentation"}
	revision["agent"].(M)["source_step_ids"] = []string{"create_draft"}
	for _, tc := range []struct {
		name     string
		steps    []M
		rejected []string
	}{
		{"one assignment for every slide runs once per object", []M{anyObject}, nil},
		{"one object with its number in the briefing", []M{oneObject}, nil},
		{"two assignments that name no object", []M{scoped("check_first", "Проверить первый", "", nil, nil), scoped("check_second", "Проверить второй", "", nil, nil)}, []string{"check_first", "check_second", "fan_out"}},
		{"an assignment that names its object", []M{oneBound}, nil},
		{"numbered assignments", chatPlanSlideRow(false, 3), nil},
		{"a revision is read by the assignment", []M{revision}, nil},
		{"a declared range", []M{scoped("check_slides", "Проверить слайд {slide_number}", "", nil, M{"argument": "slide_number", "from": 1, "to": 3})}, nil},
		{"a range without order", []M{scoped("check_slides", "Проверить слайды", "", nil, M{"argument": "slide_number", "from": 5, "to": 2})}, []string{"fan_out"}},
	} {
		if problem := chatPlanStructureProblem(tc.steps, catalog); (len(tc.rejected) == 0) != (problem == "") {
			t.Errorf("%s: problem = %q, want rejected %v", tc.name, problem, len(tc.rejected) > 0)
		} else if problem != "" {
			for _, word := range tc.rejected {
				if !strings.Contains(problem, word) {
					t.Errorf("%s: the model is not told about %s: %s", tc.name, word, problem)
				}
			}
		}
	}
	expanded := chatAcceptedPlanSteps([]M{scoped("check_slides", "Проверить слайд {slide_number}", "", []M{{"argument": "resource_id", "source_step_id": "create_draft", "result_field": "resource_id"}}, M{"argument": "slide_number", "from": 2, "to": 4})}, catalog)
	if len(expanded) != 3 {
		t.Fatalf("the declared range did not become one assignment per object: %v", expanded)
	}
	for i, step := range expanded {
		definition := obj(step, "agent")
		bindings := workflowRecords(definition["argument_bindings"])
		if definition["fan_out"] != nil || str(step, "id") != "check_slides_"+strconv.Itoa(i+2) || str(step, "title") != "Проверить слайд "+strconv.Itoa(i+2) || len(bindings) != 2 || num(bindings[1], "value") != float64(i+2) || str(bindings[0], "source_step_id") != "create_draft" {
			t.Fatalf("assignment %d lost its inputs or its range: %v", i+2, step)
		}
	}
}

// A compact assignment that names no object runs once per object that a
// completed result counts; one that names its object, or uncounted objects,
// run once.
func TestChatDelegatedFanOut(t *testing.T) {
	var catalog []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		tool["id"] = "office:" + str(tool, "id")
	}
	compact := chatPlanAgentStep("inspect_slides", "Проверить слайды", 1)
	obj(compact, "agent")["argument_bindings"] = []M{}
	draft := M{"status": "COMPLETED", "tool_id": "office:create_presentation", "execution_step_id": "create_draft", "result": M{"resource_id": "00000000-0000-4000-8000-000000000001", "slides_count": float64(10)}}
	if fan := chatDelegatedFanOut(M{}, obj(compact, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{draft}, "k"); len(fan) == 0 || int(num(fan, "total")) != 10 || int(num(fan, "number")) != 1 || str(fan, "argument") != "slide_number" {
		t.Fatalf("the counted objects do not fan out: %v", fan)
	}
	numbered := chatPlanAgentStep("check_slide_3", "Проверить слайд 3", 3)
	if fan := chatDelegatedFanOut(M{}, obj(numbered, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{draft}, "k"); fan != nil {
		t.Fatalf("an assignment that names its object was fanned out: %v", fan)
	}
	single := workflowClone(draft)
	obj(single, "result")["slides_count"] = float64(1)
	if fan := chatDelegatedFanOut(M{}, obj(compact, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{single}, "k"); fan != nil {
		t.Fatalf("a single object was fanned out: %v", fan)
	}
	agent := M{}
	first := chatDelegatedFanOut(agent, obj(compact, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{draft}, "k")
	first["number"] = 4
	if again := chatDelegatedFanOut(agent, obj(compact, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{draft}, "k"); int(num(again, "number")) != 4 {
		t.Fatal("the progress of the range was not kept")
	}
	if other := chatDelegatedFanOut(agent, obj(compact, "agent"), []M{chatCatalogTool(catalog, "office:inspect_presentation_slide")}, []M{draft}, "other"); int(num(other, "number")) != 1 {
		t.Fatal("a new assignment inherited the progress of the previous one")
	}
}

// The model is told once about a step that exceeded its declared call.
func TestChatFirstDeclaredCallReturn(t *testing.T) {
	agent, step := M{}, M{"id": "save_pptx", "tool_id": "office:save_presentation"}
	if !chatFirstDeclaredCallReturn(agent, step) {
		t.Fatal("the first excess was not returned")
	}
	if chatFirstDeclaredCallReturn(agent, step) || str(step, "tool_id") != "" {
		t.Fatal("the same step was returned again instead of proceeding")
	}
	if !chatFirstDeclaredCallReturn(agent, M{"id": "show", "tool_id": "office:preview_presentation"}) {
		t.Fatal("another step's first excess was not returned")
	}
}

// The tools of the agents that follow the current step are reserved for them.
func TestChatReservedAgentTools(t *testing.T) {
	state, _ := chatExecutionPlanCandidate(M{"execution_plan": chatPlanSlideRow(false, 3)}, M{})
	state["cursor"] = 2
	reserved := chatReservedAgentTools(state)
	if len(reserved) != 1 || !reserved["office:inspect_presentation_slide"] || reserved["office:create_presentation"] || reserved["office:preview_presentation"] {
		t.Fatalf("reserved tools of the following agents: %v", reserved)
	}
	step := workflowRecords(state["steps"])[2]
	step["agent"], step["tool_id"] = nil, "office:create_presentation"
	calls := []M{{"tool_id": "office:inspect_presentation_slide", "arguments": M{"slide_number": 3}}}
	if excess := chatDeclaredCallExcess(step, calls, nil, reserved); excess != "office:inspect_presentation_slide" {
		t.Fatalf("the parent took the tool of a following agent: %q", excess)
	}
	if excess := chatDeclaredCallExcess(step, []M{{"tool_id": "core.review"}}, nil, reserved); excess != "" {
		t.Fatalf("a question to the user was taken for an agent's tool: %q", excess)
	}
}

// Tool search is bounded and relevant. A query that matches nothing returns
// an empty list instead of the whole catalog.
func TestToolSearchIsBoundedAndRelevant(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		catalog := q.toolCatalog()
		if len(catalog) == 0 {
			t.Fatal("fixture has no tools")
		}
		exact := q.searchTools("core.review", 0)
		if n := len(workflowRecords(exact["items"])); n != 1 {
			t.Fatalf("an exact id must select one tool, got %d", n)
		}
		// A search by exact plugin id returned all 94 tools of the installed application.
		id := str(catalog[len(catalog)-1], "id")
		byID := q.searchTools("  "+strings.ToUpper(id)+" ", 0)
		if items := workflowRecords(byID["items"]); len(items) != 1 || str(items[0], "id") != id {
			t.Fatalf("a search by exact id %s must select that tool only, got %d", id, len(items))
		}
		missed := q.searchTools("zzzqqqxxx zzzqqqxxx", 0)
		if items := workflowRecords(missed["items"]); len(items) != 0 || missed["truncated"] == true || !strings.Contains(str(missed, "instruction"), "не найдено") {
			t.Fatalf("a query without matches returned the catalog: %d tools", len(items))
		}
		many := q.searchTools("задач", 1000)
		if n := len(workflowRecords(many["items"])); n > toolSearchMaxLimit {
			t.Fatalf("search returned %d tools", n)
		}
	})
}

// Old calls and old rejections keep their outcome and identifiers; the latest
// calls and the latest rejections keep their arguments for correction.
func TestChatObservationsOmitOldCallArguments(t *testing.T) {
	slide := func(n int) M {
		return M{"resource_id": "00000000-0000-4000-8000-000000000001", "slide_number": n, "slide": M{"blocks": []M{{"type": "text", "text": strings.Repeat("Текст слайда ", 120), "box": []int{1, 1, 4, 1}}}}}
	}
	done := func(n int) M {
		return M{"tool_id": "office:put_presentation_slide", "status": "COMPLETED", "run_id": newID(), "arguments": slide(n), "result": M{"ok": true}}
	}
	rows := []M{done(1), done(2)}
	rows = append(rows, M{"tool_id": "office:put_presentation_slide", "status": "invalid_call", "arguments": slide(90), "error": "/blocks/0/box: передай четыре числа"})
	for i := 0; i < 17; i++ {
		rows = append(rows, done(100+i))
	}
	rows = append(rows, M{"tool_id": "office:put_presentation_slide", "status": "invalid_call", "arguments": slide(99), "error": "/blocks/1/box: передай четыре числа"})
	projected := chatModelObservations(rows, 1<<20) // a window that keeps every result
	args := func(i int) M { return obj(projected[i], "arguments") }
	old, olderRejected, recent, latestRejected := args(0), args(2), args(len(rows)-2), args(len(rows)-1)
	if !boolean(old, "arguments_omitted") || num(old, "slide_number") != 1 || str(old, "resource_id") == "" || old["slide"] != nil {
		t.Fatalf("the arguments of an old call were not reduced to identifiers: %v", old)
	}
	if !boolean(olderRejected, "arguments_omitted") || olderRejected["slide"] != nil {
		t.Fatalf("the arguments of an old rejection were not reduced: %v", olderRejected)
	}
	if boolean(recent, "arguments_omitted") || len(recent) <= 2 {
		t.Fatal("the arguments of a recent call were lost")
	}
	if boolean(latestRejected, "arguments_omitted") || latestRejected["slide"] == nil {
		t.Fatal("the arguments of the latest rejection were lost; the model corrects it from them")
	}
	if len(slide(1)) == 0 || len(rows[0]["arguments"].(M)["slide"].(M)["blocks"].([]M)) != 1 {
		t.Fatal("the stored observation was modified")
	}
}

// An assignment that names no object is the one over these objects only
// while no other assignment names one: beside numbered assignments it would
// run once per object again. An assignment that mixes a call over the whole
// object with instruments of separate objects has no object to name and is
// returned too (live lab, devx model: the final preview written as an agent
// with the slide tools after the fan-out over the slides).
func TestChatPlanUnnumberedAssignmentBesideNumbered(t *testing.T) {
	var catalog []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		tool["id"] = "office:" + str(tool, "id")
	}
	shows := M{"tool_ids": []string{"office:preview_presentation", "office:inspect_presentation_slide", "office:put_presentation_slide"}, "briefing": "Показать готовую презентацию; при замечаниях исправить",
		"argument_bindings": []M{{"argument": "resource_id", "source_step_id": "create_draft", "result_field": "resource_id"}}}
	final := func(id string, agent M) M {
		return M{"id": id, "title": "Показать готовую презентацию", "agent": agent}
	}
	plan := chatPlanSlideRow(false, 2)[:3]
	if problem := chatPlanStructureProblem(plan, catalog); problem != "" {
		t.Fatal("the fixture plan must be valid", problem)
	}
	problem := chatPlanStructureProblem(append(plan, final("show_ready_preview", shows)), catalog)
	if !strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) || !strings.Contains(problem, "show_ready_preview") || !strings.Contains(problem, "slide_number") {
		t.Fatal("an unnumbered assignment beside numbered ones was accepted", problem)
	}
	if problem := chatPlanStructureProblem([]M{final("show_ready_preview", shows)}, catalog); !strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) {
		t.Fatal("a mixed assignment without an object was accepted on its own", problem)
	}
	// Every instrument needs the number: one assignment that runs once per object.
	perObject := copyMap(shows)
	perObject["tool_ids"] = []string{"office:inspect_presentation_slide", "office:put_presentation_slide"}
	if problem := chatPlanStructureProblem([]M{final("check_slides", perObject)}, catalog); problem != "" {
		t.Fatal("the one assignment over the objects must stay accepted", problem)
	}
	numbered := copyMap(shows)
	numbered["argument_bindings"] = []M{{"argument": "resource_id", "source_step_id": "create_draft", "result_field": "resource_id"}, {"argument": "slide_number", "value": 2}}
	if problem := chatPlanStructureProblem(append(plan, final("show_ready_preview", numbered)), catalog); problem != "" {
		t.Fatal("an assignment that names its object was returned", problem)
	}
	// The parent's own step is the common action over all objects.
	parent := chatPlanParentStep("show_preview", "Показать презентацию")
	parent["tool_id"] = "office:preview_presentation"
	if problem := chatPlanStructureProblem(append(plan, parent), catalog); problem != "" {
		t.Fatal("the parent's preview was returned", problem)
	}
}

// One call that brings the user's result is the parent's step, not an
// assignment (live lab, devx model: a single read of a known cell written as
// an agent with that one instrument). A conditional call, an instrument that
// needs the number of an object, and an assignment others depend on stay.
func TestChatPlanSingleCallAssignment(t *testing.T) {
	var catalog []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &catalog))
	for _, tool := range catalog {
		tool["id"] = "office:" + str(tool, "id")
	}
	read := func(sources []string) M {
		step := chatPlanAgentStep("read_cell", "Прочитать ячейку B3", 1)
		definition := step["agent"].(M)
		definition["tool_ids"] = []string{"office:read_sheet"}
		definition["argument_bindings"] = []M{{"argument": "file_id", "value": "00000000-0000-4000-8000-000000000013"}}
		definition["source_step_ids"] = sources
		return step
	}
	problem := chatPlanStructureProblem([]M{read(nil)}, catalog)
	if !strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) || !strings.Contains(problem, "read_cell") || !strings.Contains(problem, "office:read_sheet") {
		t.Fatal("a single call written as an assignment was accepted", problem)
	}
	// A conditional call is an assignment: it judges the condition first.
	verify := chatPlanParentStep("verify_sheet", "Проверить лист")
	conditioned := []M{verify, read([]string{"verify_sheet"})}
	if problem := chatPlanStructureProblem(conditioned, catalog); problem != "" {
		t.Fatal("a conditional call was returned", problem)
	}
	// An instrument that needs the number of an object: one assignment per object.
	numbered := chatPlanAgentStep("inspect_slides", "Проверить слайды", 1)
	obj(numbered, "agent")["argument_bindings"] = []M{}
	if problem := chatPlanStructureProblem([]M{numbered}, catalog); problem != "" {
		t.Fatal("an assignment over numbered objects was returned", problem)
	}
	// A single read that several assignments share is their source.
	shared := read(nil)
	dependents := []M{shared}
	for _, id := range []string{"fix_slide", "check_slide"} {
		dependent := chatPlanAgentStep(id, "Работа со слайдом 1", 1)
		obj(dependent, "agent")["source_step_ids"] = []string{"create_draft", "read_cell"}
		dependents = append(dependents, dependent)
	}
	if problem := chatPlanStructureProblem(dependents, catalog); problem != "" {
		t.Fatal("a source shared by several assignments was returned", problem)
	}
}

// A rule the model may overrule by insisting returns the plan twice; the
// third time the plan is taken as the model wrote it.
func TestChatPlanInsistedStructureIsAccepted(t *testing.T) {
	s := testServer(t)
	turn, _ := compactionConversation(t, s, 1)
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"], "mode": "live"}
		catalog := q.toolCatalog()
		var tool M
		for _, candidate := range catalog {
			if !boolean(candidate, "side_effects") && len(chatIndexArguments([]M{candidate})) == 0 {
				tool = candidate
				break
			}
		}
		if tool == nil {
			t.Fatal("the fixture needs an instrument without an object number")
		}
		agent, decision := M{}, M{"execution_plan": []M{{"id": "one_call", "title": "Один вызов", "expected_result": "Результат одного вызова", "agent": M{"tool_ids": []string{str(tool, "id")}, "briefing": "Один вызов"}}}}
		original := q.get("chat_requests", str(turn, "id"))
		for attempt := 1; attempt <= 2; attempt++ {
			if problem := q.chatExecutionPlanAccept(decision, agent, original, M{}, catalog); !strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) {
				t.Fatalf("attempt %d: the rule was not returned: %q", attempt, problem)
			}
		}
		if problem := q.chatExecutionPlanAccept(decision, agent, original, M{}, catalog); problem != "" || len(workflowRecords(decision["execution_plan"])) != 1 {
			t.Fatal("an insisted plan was not taken as written", problem)
		}
		if len(workflowRecords(agent["plan_structure_returns"])) != 0 {
			t.Fatal("the returns of the accepted plan were not forgotten")
		}
	})
}

// Readings and the change that follows from them are one assignment: a
// reading that exactly one assignment consumes is returned (live lab, both
// profiles: the inspection of a diagram apart from its repair). A reading
// several assignments use, a reading nothing consumes, and an assignment
// that changes something stay.
func TestChatPlanReadingPhaseAssignment(t *testing.T) {
	catalog := []M{
		{"id": "drawio:inspect_drawio", "side_effects": false},
		{"id": "drawio:edit_drawio", "side_effects": true},
		{"id": "jira:jira_issue_get", "side_effects": false},
		{"id": "jira:jira_issue_attach", "side_effects": true},
		{"id": "core.files.list", "side_effects": false},
	}
	agent := func(id string, tools []string, sources []string) M {
		return M{"id": id, "title": id, "expected_result": "Результат", "agent": M{"tool_ids": tools, "source_step_ids": sources}}
	}
	preview := chatPlanParentStep("preview", "Показать диаграмму")
	problem := chatPlanStructureProblem([]M{agent("inspect", []string{"drawio:inspect_drawio"}, nil), agent("edit", []string{"drawio:edit_drawio"}, []string{"inspect"}), preview}, catalog)
	if !strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) || !strings.Contains(problem, "inspect") || strings.Contains(problem, "edit, ") {
		t.Fatal("a reading apart from the change that consumes it was accepted", problem)
	}
	// One assignment holds the reading and the change.
	if problem := chatPlanStructureProblem([]M{agent("repair", []string{"drawio:inspect_drawio", "drawio:edit_drawio"}, nil), preview}, catalog); problem != "" {
		t.Fatal("a reading with its change in one assignment was returned", problem)
	}
	// A reading that several assignments use is a shared step.
	shared := []M{agent("read_issue", []string{"jira:jira_issue_get"}, nil), agent("attach", []string{"jira:jira_issue_attach"}, []string{"read_issue"}), agent("transition", []string{"jira:jira_issue_attach"}, []string{"read_issue"})}
	if problem := chatPlanStructureProblem(shared, catalog); problem != "" {
		t.Fatal("a shared reading was returned", problem)
	}
	// A reading nothing consumes is a result of its own.
	if problem := chatPlanStructureProblem([]M{agent("collect", []string{"jira:jira_issue_get", "core.files.list"}, nil)}, catalog); problem != "" {
		t.Fatal("a reading of its own was returned", problem)
	}
	// An assignment that changes something is not a reading.
	if problem := chatPlanStructureProblem([]M{agent("attach", []string{"jira:jira_issue_attach"}, nil), agent("verify", []string{"jira:jira_issue_get"}, []string{"attach"})}, catalog); problem != "" {
		t.Fatal("a change before a verification was returned", problem)
	}
}

// Planning is offered the whole catalog while it takes a small share of the
// window: work of any kind meets its instruments without a search first.
// Descriptions that no longer fit give way to identifier and name; a catalog
// whose names do not fit keeps the execution selection and what matches.
func TestChatPlanningCatalogOffersTheWholeCatalog(t *testing.T) {
	catalog := []M{}
	for i := 0; i < 60; i++ {
		catalog = append(catalog, M{"id": fmt.Sprintf("synthetic.tool_%02d", i), "name": "Синтетический инструмент", "description": strings.Repeat("Описание инструмента. ", 8), "side_effects": false,
			"input_schema": M{"type": "object", "properties": M{"query": M{"type": "string", "description": strings.Repeat("Полное описание аргумента. ", 40)}}}})
	}
	selected := []M{catalog[0], catalog[1]}
	offered := chatPlanningCatalog(catalog, selected, "синтетический инструмент", 131072)
	if len(offered) != len(catalog) || len(str(chatCatalogTool(chatDecisionTools(offered, "planning", M{}, M{}), "synthetic.tool_59"), "description")) == 0 {
		t.Fatal("a catalog whose summaries fit was not offered whole with descriptions", len(offered))
	}
	catalog = append(catalog, M{"id": "synthetic.report_writer", "name": "Записать отчёт", "description": "Записывает отчёт", "side_effects": true})
	// Descriptions do not fit an unknown window: every instrument by name.
	small := chatPlanningCatalog(catalog, selected, "записать отчёт", 1024)
	last := chatCatalogTool(chatDecisionTools(small, "planning", M{}, M{}), "synthetic.tool_59")
	if len(small) != len(catalog) || last["description"] != nil || last["id"] != "synthetic.tool_59" || catalog[59]["brief"] != nil {
		t.Fatalf("the compact catalog lost an instrument, kept a description or marked the shared catalog: %d %v", len(small), last)
	}
	// Names that do not fit either keep the selection and what matches.
	huge := append([]M{}, catalog...)
	for i := 0; i < 400; i++ {
		huge = append(huge, M{"id": fmt.Sprintf("synthetic.huge_%03d", i), "name": "Дополнительный инструмент", "description": "Вспомогательные данные"})
	}
	fallback := chatPlanningCatalog(huge, selected, "записать отчёт", 1024)
	if len(fallback) != 3 || chatCatalogTool(fallback, "synthetic.report_writer") == nil || chatCatalogTool(fallback, "synthetic.tool_59") != nil {
		t.Fatal("names that do not fit did not keep the selection and the matching instrument", len(fallback))
	}
	// The catalog search alone is an assignment that goes on to find its tools.
	searching := M{"id": "find_and_draw", "title": "Найти инструменты и нарисовать", "expected_result": "Схема показана",
		"agent": M{"tool_ids": []string{chatToolSearchID}, "briefing": "Найти инструменты схемы и нарисовать её"}}
	if problem := chatPlanStructureProblem([]M{searching}, []M{{"id": chatToolSearchID}, {"id": "synthetic.draw", "side_effects": true}}); problem != "" {
		t.Fatal("an assignment that starts with the catalog search was returned", problem)
	}
}

// An assignment verifies its result. Live, a report was created and the
// assignment then failed on «инструмент вне задания»: the agent reached for
// the document reader, which the planner had not given it.
func TestChatAssignmentInstrumentsAddTheReadersOfItsWriters(t *testing.T) {
	var office []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &office))
	var drawio []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/drawio/tools.json")), &drawio))
	// The installed catalog prefixes a plugin's tools with its identifier.
	for plugin, tools := range map[string][]M{"office": office, "drawio": drawio} {
		for _, tool := range tools {
			tool["id"] = plugin + ":" + str(tool, "id")
			if plugin == "office" && str(tool, "id") == "office:extract_text" || plugin == "drawio" && str(tool, "id") == "drawio:inspect_drawio" {
				tool["file_reader"] = M{"tool_id": tool["id"]}
			}
		}
	}
	catalog := append(append([]M{{"id": "core.files.read_text", "side_effects": false}, {"id": "jira:jira_issue_create", "side_effects": true}}, office...), drawio...)
	instruments := chatAssignmentInstruments(catalog, []string{"core.files.read_text", "office:create_document"})
	if strings.Join(instruments, ",") != "core.files.read_text,office:create_document,office:extract_text" {
		t.Fatalf("the document writer did not bring its plugin's automatic reader: %v", instruments)
	}
	instruments = chatAssignmentInstruments(catalog, []string{"drawio:create_drawio", "drawio:preview_drawio", "jira:jira_issue_create", "drawio:inspect_drawio"})
	if strings.Join(instruments, ",") != "drawio:create_drawio,drawio:preview_drawio,jira:jira_issue_create,drawio:inspect_drawio" {
		t.Fatalf("a named reader was duplicated or a plugin without readers gained one: %v", instruments)
	}
	if instruments = chatAssignmentInstruments(catalog, []string{"core.files.read_text", "office:read_document"}); len(instruments) != 2 {
		t.Fatalf("an assignment without a writing instrument gained one: %v", instruments)
	}
}
