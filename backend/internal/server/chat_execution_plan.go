package server

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The task plan survives individual batches, context enrichment and worker
// restarts. A batch can complete only the current step, never an arbitrary one.
func chatExecutionPlanCandidate(decision, agent M) (M, string) {
	previous := obj(agent, "execution_plan")
	raw, supplied := decision["execution_plan"]
	if !supplied {
		return workflowClone(previous), ""
	}
	steps := workflowRecords(raw)
	if len(steps) == 0 || len(steps) > 100 {
		return nil, "execution_plan must contain 1–100 steps"
	}
	seen := map[string]bool{}
	confirmed := stringSet{}
	for _, source := range chatConfirmedSteps(agent) {
		confirmed[str(source, "step_id")] = true
	}
	for _, step := range steps {
		id := str(step, "id")
		if !chatStepIDPattern.MatchString(id) || seen[id] {
			return nil, "execution_plan step IDs must be unique identifiers"
		}
		if strings.TrimSpace(str(step, "title")) == "" || len([]rune(str(step, "title"))) > 500 || strings.TrimSpace(str(step, "expected_result")) == "" || len([]rune(str(step, "expected_result"))) > 2000 {
			return nil, "each execution_plan step needs a title and expected_result"
		}
		definition := obj(step, "agent")
		bound := stringSet{}
		for _, binding := range workflowRecords(definition["argument_bindings"]) {
			name, source := str(binding, "argument"), str(binding, "source_step_id")
			if bound[name] {
				return nil, fmt.Sprintf("step %q binds %q more than once", id, name)
			}
			if source != "" && (!slices.Contains(stringsArray(definition["source_step_ids"]), source) || !seen[source] && !confirmed[source]) {
				return nil, fmt.Sprintf("step %q must bind %q from a declared preceding or confirmed source step", id, name)
			}
			bound[name] = true
		}
		seen[id] = true
	}
	reason := strings.TrimSpace(str(decision, "replan_reason"))
	if len(previous) > 0 && hash(previous["steps"]) == hash(steps) && (reason == "" || chatExecutionPlanCurrent(previous) != nil) {
		// An acknowledgement of the accepted plan is not a new plan.
		return workflowClone(previous), ""
	}
	if problem := chatPlanParentRowProblem(steps); problem != "" {
		return nil, problem
	}
	if problem := chatPlanParentCallsProblem(steps); problem != "" {
		return nil, problem
	}
	if len(previous) > 0 && reason == "" {
		return nil, "changing the accepted execution_plan requires replan_reason; reading data or skills alone is enrichment, not replanning"
	}
	cursor, completed := 0, []M{}
	// A revised unfinished plan may retain its completed prefix or omit it.
	// Completed IDs cannot become new work simply by renaming their titles.
	if chatExecutionPlanCurrent(previous) != nil {
		finished := map[string]M{}
		for index, step := range workflowRecords(previous["steps"]) {
			if index < int(num(previous, "cursor")) {
				finished[str(step, "id")] = step
			}
		}
		for index, step := range steps {
			id := str(step, "id")
			if old := finished[id]; old != nil {
				if hash(old) != hash(step) || index != cursor {
					return nil, fmt.Sprintf("execution_plan step %q is already completed; omit it or retain the unchanged completed prefix. For a necessary repair use a new step ID and replan_reason", id)
				}
				cursor++
				for _, result := range workflowRecords(previous["completed"]) {
					if str(result, "step_id") == id {
						completed = append(completed, workflowClone(result))
					}
				}
			}
		}
	}
	generation := num(previous, "generation") + 1
	return M{"steps": steps, "cursor": cursor, "completed": completed, "generation": generation, "revision": hash(M{"steps": steps, "generation": generation}), "reason": reason}, ""
}

var chatStepOrdinal = regexp.MustCompile(`[0-9]+`)
var chatStepTitleDetail = regexp.MustCompile(`«[^»]*»|“[^”]*”|"[^"]*"|\([^)]*\)|\[[^\]]*\]`)
var chatStepTitlePunct = regexp.MustCompile(`[^\p{L}\p{N}#]+`)

// chatStepOrdinalTemplate makes sibling steps written for one object each
// comparable: "inspect_slide_3" becomes "inspect_slide_#".
func chatStepOrdinalTemplate(text string) (string, bool) {
	template := strings.TrimSpace(chatStepOrdinal.ReplaceAllString(strings.ToLower(text), "#"))
	return template, template != strings.ToLower(strings.TrimSpace(text))
}

// Titles of such siblings differ by the object's number or name only.
func chatStepTitleTemplate(title string) string {
	title, _ = chatStepOrdinalTemplate(chatStepTitleDetail.ReplaceAllString(title, ""))
	return strings.TrimSpace(chatStepTitlePunct.ReplaceAllString(title, " "))
}

// A numbered row of parent steps repeats one action for each object of a set.
// A method describes that work as a single actor's loop; the planner must turn
// it into one agent per object. A parent step is one call or a shared action.
func chatPlanParentRowProblem(steps []M) string {
	type row struct {
		members [][2]string
		first   int
	}
	rows := map[string]*row{}
	for index, step := range steps {
		if len(obj(step, "agent")) > 0 {
			continue
		}
		template, numbered := chatStepOrdinalTemplate(str(step, "id"))
		if !numbered {
			continue
		}
		if rows[template] == nil {
			rows[template] = &row{first: index}
		}
		rows[template].members = append(rows[template].members, [2]string{str(step, "id"), str(step, "title")})
	}
	var broken *row
	for _, current := range rows {
		switch len(current.members) {
		case 1:
			continue
		case 2:
			// Two numbered steps may be unrelated work with lazy identifiers.
			first := chatStepTitleTemplate(current.members[0][1])
			if first == "" || first != chatStepTitleTemplate(current.members[1][1]) {
				continue
			}
		}
		if broken == nil || current.first < broken.first {
			broken = current
		}
	}
	if broken == nil {
		return ""
	}
	ids := make([]string, len(broken.members))
	for i, member := range broken.members {
		ids[i] = member[0]
	}
	return "правило исполнителей нарушено: шаги " + strings.Join(ids, ", ") + " назначены родителю (agent=null), хотя каждый из них работает с одним объектом. Заведи для каждого объекта отдельный шаг с agent: в tool_ids — инструменты проверки, чтения и правки одного объекта, в source_step_ids — шаг, создающий общий ресурс, в argument_bindings — идентификатор этого ресурса и номер объекта. agent=null оставь для одного вызова или общего действия над всеми объектами. Если это разные однократные действия, дай шагам разные идентификаторы и названия без общего номера."
}

// A plan of several steps that delegates nothing describes all the work as
// the parent's. The parent names the single call behind each such step; work
// that needs several calls cannot be named this way and is delegated instead
// of being described as one general step. One step alone is a plain request.
func chatPlanParentCallsProblem(steps []M) string {
	if len(steps) < 2 {
		return ""
	}
	missing := []string{}
	for _, step := range steps {
		if len(obj(step, "agent")) > 0 {
			return ""
		}
		if strings.TrimSpace(str(step, "tool_id")) == "" {
			missing = append(missing, str(step, "id"))
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "план из нескольких шагов не делегирует ни одного задания, а шаги " + strings.Join(missing, ", ") + " не называют свой единственный вызов. Укажи в tool_id каждого шага родителя (agent=null) инструмент одного вызова из доступных tools. Работа из нескольких вызовов, проверки и правки — задание агента: agent с tool_ids, briefing, source_step_ids и source_run_ids."
}

var chatIndexArgument = regexp.MustCompile(`(?:^|_)(?:number|index|no|num|idx)$`)

// chatIndexArguments names the object-number arguments of an assignment:
// integers that every tool requires and whose name says it is a number or an
// index. A revision is read by the assignment itself and is not a number of
// an object.
func chatIndexArguments(tools []M) []string {
	names := []string{}
	for _, tool := range tools {
		for name := range obj(obj(tool, "input_schema"), "properties") {
			if chatIndexArgument.MatchString(name) && chatRequiredByEveryTool(tools, name) && chatIntegerToolArgument(tools, name) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}

func chatRequiredByEveryTool(tools []M, name string) bool {
	for _, tool := range tools {
		if !slices.Contains(stringsArray(obj(tool, "input_schema")["required"]), name) {
			return false
		}
	}
	return true
}

// One assignment serves one object. A tool that needs the object's number
// gets it as a bound argument, or the assignment declares fan_out. A single
// assignment that names no object is accepted and, when a completed result
// counts the objects, runs once per object (chatDelegatedFanOut), but only
// while it is the one assignment over these objects: beside assignments
// that name theirs it would run once per object again. Several such
// assignments cannot be told apart and are returned with the rule.
func chatPlanIndexAssignmentProblem(steps, catalog []M) string {
	unnamed := chatUnnumberedIndexAssignments(steps, catalog)
	if len(unnamed) >= 2 {
		return "задания " + strings.Join(unnamed, ", ") + " не называют объекты, с которыми работают, и их нельзя различить. Для одного объекта закрепи номер в argument_bindings задания. Для ряда объектов оставь одно задание с fan_out {argument:<аргумент номера>,from:1,to:N} — ядро создаст отдельное задание на каждый объект."
	}
	if len(unnamed) == 1 {
		if problem := chatUnnumberedBesideNumbered(steps, catalog, unnamed[0]); problem != "" {
			return problem
		}
	}
	return chatPlanMixedAssignmentProblem(steps, catalog)
}

// chatUnnumberedBesideNumbered returns the rule for the one assignment that
// names no object when other assignments of the plan name theirs: it would
// run once per object again, beside them.
func chatUnnumberedBesideNumbered(steps, catalog []M, id string) string {
	named := map[string]bool{}
	for _, step := range steps {
		if str(step, "id") != id {
			for _, binding := range workflowRecords(obj(step, "agent")["argument_bindings"]) {
				named[str(binding, "argument")] = true
			}
		}
	}
	for _, step := range steps {
		if str(step, "id") != id {
			continue
		}
		for _, toolID := range stringsArray(obj(step, "agent")["tool_ids"]) {
			tool := chatCatalogTool(catalog, toolID)
			if tool == nil {
				continue
			}
			for _, argument := range chatIndexArguments([]M{tool}) {
				if named[argument] {
					return chatPlanBoundedProblemPrefix + "задание " + id + " использует инструменты, которым нужен " + argument + ", но не называет объект, когда другие задания плана закрепляют номера. Работа по отдельным объектам уже распределена. Общее действие над всеми объектами (сохранить, показать результат) оформи шагом родителя: agent=null и tool_id этого вызова, без инструментов отдельных объектов. Либо закрепи номер объекта в argument_bindings."
				}
			}
		}
	}
	return ""
}

// chatPlanBoundedProblemPrefix marks the rules the model may overrule by
// insisting: a plan returned twice for the same rule is taken as written.
const chatPlanBoundedProblemPrefix = "исполнители: "

// An assignment that holds both a call over the whole object and instruments
// of separate objects, without the number of an object, is neither the
// parent's common step nor one assignment per object: its instruments of
// separate objects have no object to name (live lab, devx model: the final
// preview written as an agent with the slide tools after the fan-out over
// the slides). The number is an instrument's only when every instrument of
// the assignment has it, so such an assignment is not run per object either.
func chatPlanMixedAssignmentProblem(steps, catalog []M) string {
	for _, step := range steps {
		definition := obj(step, "agent")
		if len(definition) == 0 || len(obj(definition, "fan_out")) > 0 {
			continue
		}
		bound := map[string]bool{}
		for _, binding := range workflowRecords(definition["argument_bindings"]) {
			bound[str(binding, "argument")] = true
		}
		whole, unbound := false, []string{}
		for _, id := range stringsArray(definition["tool_ids"]) {
			tool := chatCatalogTool(catalog, id)
			if tool == nil {
				continue
			}
			arguments := chatIndexArguments([]M{tool})
			if len(arguments) == 0 {
				whole = true
			}
			for _, argument := range arguments {
				if !bound[argument] && !slices.Contains(unbound, argument) {
					unbound = append(unbound, argument)
				}
			}
		}
		if whole && len(unbound) > 0 {
			return chatPlanBoundedProblemPrefix + "задание " + str(step, "id") + " смешивает общий вызов над всеми объектами и инструменты отдельных объектов, которым нужен " + strings.Join(unbound, ", ") + ", но не называет объект. Общее действие над всеми объектами (сохранить, показать результат) оформи шагом родителя: agent=null и tool_id этого вызова. Работу по отдельному объекту оставь заданию с закреплённым " + strings.Join(unbound, ", ") + "."
		}
	}
	return ""
}

// A call that one instrument brings to the user's result is the parent's
// step, not an assignment (live lab, devx model: a single read of a known
// cell written as an agent with that one instrument). Such an assignment is
// returned with the rule when nothing depends on it and it depends on
// nothing: a conditional call is an assignment, it judges the condition
// first, and an instrument that needs the number of an object is one
// assignment per object.
func chatPlanSingleCallAssignmentProblem(steps, catalog []M) string {
	dependents := map[string]int{}
	for _, step := range steps {
		for _, source := range stringsArray(obj(step, "agent")["source_step_ids"]) {
			dependents[source]++
		}
	}
	for _, step := range steps {
		definition := obj(step, "agent")
		ids := stringsArray(definition["tool_ids"])
		if len(definition) == 0 || len(ids) != 1 || len(obj(definition, "fan_out")) > 0 || len(stringsArray(definition["source_step_ids"])) > 0 || dependents[str(step, "id")] > 0 {
			continue
		}
		tool := chatCatalogTool(catalog, ids[0])
		// A search is never the result the user asked for: an assignment
		// holding only the catalog search goes on to find what it needs.
		if tool == nil || ids[0] == chatToolSearchID || len(chatIndexArguments([]M{tool})) > 0 {
			continue
		}
		return chatPlanBoundedProblemPrefix + "задание " + str(step, "id") + " приводится одним вызовом " + ids[0] + ", а оформлено заданием агента. Один вызов, доводящий дело до нужного пользователю результата, выполняет родитель: agent=null и tool_id этого вызова."
	}
	return ""
}

// Readings, the change that follows from them and the check of its result are
// one assignment. A model may still write the reading as an assignment of its
// own that exactly one assignment consumes (live lab, both profiles: the
// inspection of a diagram apart from its repair, the inspection of the
// attachments apart from attaching them). Such a reading is returned with the
// rule. A reading that several assignments use is a shared step, and a
// reading nothing consumes is a result of its own: both stay.
func chatPlanReadingPhaseAssignmentProblem(steps, catalog []M) string {
	dependents := map[string]int{}
	for _, step := range steps {
		for _, source := range stringsArray(obj(step, "agent")["source_step_ids"]) {
			dependents[source]++
		}
	}
	for _, step := range steps {
		definition := obj(step, "agent")
		ids := stringsArray(definition["tool_ids"])
		if len(definition) == 0 || len(ids) == 0 || len(obj(definition, "fan_out")) > 0 || dependents[str(step, "id")] != 1 {
			continue
		}
		reads := true
		for _, id := range ids {
			if tool := chatCatalogTool(catalog, id); tool == nil || boolean(tool, "side_effects") {
				reads = false
				break
			}
		}
		if !reads {
			continue
		}
		return chatPlanBoundedProblemPrefix + "задание " + str(step, "id") + " только читает, и его результат использует одно задание. Взаимосвязанные чтение, изменение и проверка его результата — одна подзадача: передай инструменты чтения тому заданию, которое их использует, и убери " + str(step, "id") + " из плана."
	}
	return ""
}

// chatPlanExecutorRules are the rules of the executor that a shaped plan may
// still break; the first one broken is returned to the model.
var chatPlanExecutorRules = []func([]M, []M) string{chatPlanIndexAssignmentProblem, chatPlanSingleCallAssignmentProblem, chatPlanReadingPhaseAssignmentProblem}

// chatUnnumberedIndexAssignments lists assignments whose tools need the number
// of an object that the assignment does not name.
func chatUnnumberedIndexAssignments(steps, catalog []M) []string {
	var unnamed []string
	for _, step := range steps {
		definition := obj(step, "agent")
		if len(definition) == 0 {
			continue
		}
		var tools []M
		for _, id := range stringsArray(definition["tool_ids"]) {
			if tool := chatCatalogTool(catalog, id); tool != nil {
				tools = append(tools, tool)
			}
		}
		for _, name := range chatIndexArguments(tools) {
			if !slices.ContainsFunc(workflowRecords(definition["argument_bindings"]), func(binding M) bool { return str(binding, "argument") == name }) {
				unnamed = append(unnamed, str(step, "id"))
				break
			}
		}
	}
	return unnamed
}

// fan_out declares a numbered range of objects, one assignment per object.
func chatPlanFanOutProblem(steps []M) string {
	for _, step := range steps {
		fan := obj(obj(step, "agent"), "fan_out")
		if len(obj(step, "agent")) == 0 || len(fan) == 0 {
			continue
		}
		from, to := int(num(fan, "from")), int(num(fan, "to"))
		if strings.TrimSpace(str(fan, "argument")) == "" || from < 1 || to < from || to-from+1 > 100 {
			return "задание " + str(step, "id") + ": fan_out записывается как {\"argument\":\"<аргумент номера объекта>,\"from\":1,\"to\":N}, где 1 ≤ from ≤ to и не более 100 объектов; для одного объекта закрепи номер в argument_bindings"
		}
	}
	return ""
}

// chatExpandPlanFanOut writes one step per object of the range with the
// object's number bound.
func chatExpandPlanFanOut(steps []M) []M {
	out := make([]M, 0, len(steps))
	for _, step := range steps {
		definition := obj(step, "agent")
		fan := obj(definition, "fan_out")
		if len(definition) == 0 || len(fan) == 0 {
			out = append(out, step)
			continue
		}
		for number := int(num(fan, "from")); number <= int(num(fan, "to")); number++ {
			expanded, assignment := copyMap(step), copyMap(definition)
			delete(assignment, "fan_out")
			name := str(fan, "argument")
			bindings := []M{}
			for _, binding := range workflowRecords(definition["argument_bindings"]) {
				if str(binding, "argument") != name {
					bindings = append(bindings, binding)
				}
			}
			assignment["argument_bindings"] = append(bindings, M{"argument": name, "value": number})
			title := strings.ReplaceAll(str(step, "title"), "{"+name+"}", strconv.Itoa(number))
			if title == str(step, "title") {
				title = strings.TrimSpace(str(step, "title") + " " + strconv.Itoa(number))
			}
			expanded["id"], expanded["title"], expanded["agent"] = str(step, "id")+"_"+strconv.Itoa(number), title, assignment
			out = append(out, expanded)
		}
	}
	return out
}

// chatCatalogParentCallsProblem rejects a declared call the chat cannot make.
func chatCatalogParentCallsProblem(steps, catalog []M) string {
	for _, step := range steps {
		if len(obj(step, "agent")) > 0 {
			continue
		}
		if id := str(step, "tool_id"); id != "" && chatCatalogTool(catalog, id) == nil {
			return "шаг " + str(step, "id") + " называет инструмент " + id + ", недоступный в этом чате. Выбери доступный инструмент одного вызова или передай работу агенту."
		}
	}
	return ""
}

// A parent step keeps the call it declared as the step's effect. Reads,
// working memory and a question to the user may prepare that call: in the
// lab a draft step first looked for its material and a save step asked for
// it. Another changing call of the step, and a tool reserved for the agents
// of the following steps, are not the parent's work.
func chatDeclaredCallExcess(step M, calls []M, catalog []M, reserved map[string]bool) string {
	if len(obj(step, "agent")) > 0 {
		return ""
	}
	declared := str(step, "tool_id")
	if declared == "" {
		return ""
	}
	for _, call := range calls {
		id := str(call, "tool_id")
		if id == declared || reserved[id] {
			if id != declared {
				return id
			}
			continue
		}
		if tool := chatCatalogTool(catalog, id); tool != nil && chatStepEffects(tool, obj(call, "arguments")) {
			return id
		}
	}
	return ""
}

// The tools of the agents that follow the current step are their work.
func chatReservedAgentTools(state M) map[string]bool {
	reserved := map[string]bool{}
	steps := workflowRecords(state["steps"])
	for index, step := range steps {
		if index > int(num(state, "cursor")) {
			for _, id := range stringsArray(obj(step, "agent")["tool_ids"]) {
				reserved[id] = true
			}
		}
	}
	return reserved
}

// The model is told once that a batch exceeded the step's declared call. If
// its next batch insists on the same work, the step is no longer a declared
// single call and proceeds: in the lab a returned plan came back unchanged
// five times and the request ran out of time.
func chatFirstDeclaredCallReturn(agent, step M) bool {
	id := str(step, "id")
	returned := obj(agent, "declared_call_returned")
	if returned[id] != nil {
		delete(step, "tool_id")
		return false
	}
	returned[id] = true
	agent["declared_call_returned"] = returned
	return true
}

var chatStepTrailingNumber = regexp.MustCompile(`(?:^|_)([0-9]{1,4})$`)

// A step that several assignments depend on is the parent's shared step, not
// an assignment of its own. The model may still write it as a single-tool
// agent (local model, live lab 2026-11-27); such a step is returned to the
// parent with its one call declared. Assignments with bound inputs are kept.
func chatSharedStepsAreParents(steps []M) []M {
	dependents := map[string]int{}
	for _, step := range steps {
		definition := obj(step, "agent")
		for _, source := range stringsArray(definition["source_step_ids"]) {
			dependents[source]++
		}
	}
	for _, step := range steps {
		definition := obj(step, "agent")
		ids := stringsArray(definition["tool_ids"])
		if len(definition) == 0 || len(ids) != 1 || len(workflowRecords(definition["argument_bindings"])) > 0 || dependents[str(step, "id")] < 2 {
			continue
		}
		if briefing := strings.TrimSpace(str(definition, "briefing")); briefing != "" {
			step["expected_result"] = bounded(strings.TrimSpace(str(step, "expected_result")+"\nЗадание: "+briefing), 2000)
		}
		step["agent"], step["tool_id"] = nil, ids[0]
	}
	return steps
}

// Stable inputs of a scoped assignment follow from its contracts, so they do
// not depend on whether the model restated them. A numbered step binds its
// number to the integer argument that every tool of the assignment offers
// under a name sharing a word with the step. An argument that every tool
// requires is taken from a source step whose declared call returns it. The
// model's own bindings are kept.
func chatCompleteAgentBindings(steps, catalog []M) []M {
	byID := map[string]M{}
	for _, step := range steps {
		byID[str(step, "id")] = step
	}
	for _, step := range steps {
		definition := obj(step, "agent")
		var tools []M
		for _, id := range stringsArray(definition["tool_ids"]) {
			if tool := chatCatalogTool(catalog, id); tool != nil {
				tools = append(tools, tool)
			}
		}
		if len(tools) == 0 {
			continue
		}
		bindings := append([]M{}, workflowRecords(definition["argument_bindings"])...)
		bound := map[string]bool{}
		for _, binding := range bindings {
			bound[str(binding, "argument")] = true
		}
		add := func(binding M) {
			bindings = append(bindings, binding)
			bound[str(binding, "argument")] = true
		}
		everywhere, required := map[string]bool{}, map[string]bool{}
		for i, tool := range tools {
			schema := obj(tool, "input_schema")
			properties := obj(schema, "properties")
			if i == 0 {
				for name := range properties {
					everywhere[name] = true
				}
				for _, name := range stringsArray(schema["required"]) {
					required[name] = true
				}
				continue
			}
			for name := range everywhere {
				if _, present := properties[name]; !present {
					delete(everywhere, name)
				}
			}
			for name := range required {
				if !slices.Contains(stringsArray(schema["required"]), name) {
					delete(required, name)
				}
			}
		}
		if len(bindings) < 8 {
			if match := chatStepTrailingNumber.FindStringSubmatch(str(step, "id")); match != nil {
				if number, err := strconv.Atoi(match[1]); err == nil {
					indexes := chatIndexArguments(tools)
					for _, name := range slices.Sorted(maps.Keys(everywhere)) {
						if !bound[name] && chatIntegerToolArgument(tools, name) && (chatSharesWord(str(step, "id"), name) || slices.Contains(indexes, name)) {
							add(M{"argument": name, "value": number})
							break
						}
					}
				}
			}
			for _, name := range slices.Sorted(maps.Keys(required)) {
				if bound[name] || len(bindings) >= 8 {
					continue
				}
				for _, source := range stringsArray(definition["source_step_ids"]) {
					producer := chatCatalogTool(catalog, str(byID[source], "tool_id"))
					if producer == nil || len(obj(obj(obj(producer, "output_schema"), "properties"), name)) == 0 {
						continue
					}
					add(M{"argument": name, "source_step_id": source, "result_field": name})
					break
				}
			}
		}
		if len(bindings) > 0 {
			definition["argument_bindings"] = bindings
			step["agent"] = definition
		}
	}
	return steps
}

// chatIntegerToolArgument reports an integer argument of every tool.
func chatIntegerToolArgument(tools []M, name string) bool {
	for _, tool := range tools {
		switch kinds := obj(obj(obj(tool, "input_schema"), "properties"), name)["type"].(type) {
		case string:
			if kinds != "integer" {
				return false
			}
		case []any:
			if !slices.Contains(kinds, any("integer")) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func chatWords(text string) []string {
	words := []string{}
	for _, word := range strings.Split(strings.ToLower(text), "_") {
		if len([]rune(word)) >= 3 {
			words = append(words, word)
		}
	}
	return words
}

func chatSharesWord(a, b string) bool {
	return slices.ContainsFunc(chatWords(a), func(word string) bool { return slices.Contains(chatWords(b), word) })
}

func chatExecutionPlanCurrent(state M) M {
	steps := workflowRecords(state["steps"])
	i := int(num(state, "cursor"))
	if i < 0 || i >= len(steps) {
		return nil
	}
	return steps[i]
}

func chatCanContinuePlan(state M) bool {
	return boolean(state, "batch_assessment_ready") && len(obj(state, "replan_request")) == 0 &&
		len(obj(state, "execution_step")) > 0
}

// Revisions may omit completed steps. Keep their receipts as evidence even
// when those steps no longer appear in the active plan.
func chatConfirmedSteps(agent M) []M {
	plans := append([]M{}, workflowRecords(agent["execution_plan_history"])...)
	plans = append(plans, obj(agent, "execution_plan"))
	var confirmed []M
	seen := stringSet{}
	for _, plan := range plans {
		titles := map[string]string{}
		for _, step := range workflowRecords(plan["steps"]) {
			titles[str(step, "id")] = str(step, "title")
		}
		for _, result := range workflowRecords(plan["completed"]) {
			if result["verified"] == false {
				continue
			}
			key := hash(result)
			if seen[key] {
				continue
			}
			seen[key] = true
			receipt := pick(result, "step_id", "agent_runs")
			receipt["title"] = titles[str(result, "step_id")]
			receipt["result"] = bounded(str(result, "result"), 800)
			if ref := obj(result, "artifact"); len(ref) > 0 {
				receipt["artifact"] = pick(ref, "id", "revision", "file_id", "source_run_id")
			}
			confirmed = append(confirmed, receipt)
		}
	}
	return confirmed
}

func chatExecutionPlanStepProblem(decision, state M) string {
	step := chatExecutionPlanCurrent(state)
	if step == nil {
		return "execution_plan is exhausted: assess the goal and supply a new plan with replan_reason if work remains"
	}
	if decision["execution_step_id"] != step["id"] {
		return fmt.Sprintf("execute only the current execution_step_id: %s; received %q. Keep the accepted cursor; do not restart completed steps. For a necessary repair supply a revised remaining plan with replan_reason", str(step, "id"), str(decision, "execution_step_id"))
	}
	return ""
}

func (q *request) chatExecutionPlanCommit(state, agent, original M) {
	if len(state) == 0 {
		return
	}
	previous := obj(agent, "execution_plan")
	if previous["revision"] == state["revision"] && len(obj(agent, "replan_request")) == 0 {
		// An unchanged acknowledgement must not erase a verified checkpoint
		// or turn its goal assessment back into execution of the same plan.
		return
	}
	if previous["revision"] != state["revision"] {
		kind, title := "execution_plan_created", "План выполнения принят"
		if len(previous) > 0 {
			kind, title = "execution_plan_revised", "План выполнения пересмотрен"
			// Replanning sets the permission flags again at the goal review.
			chatResetPermissions(agent)
			// Retain compact evidence of old plans, not source bodies.
			history := append(workflowRecords(agent["execution_plan_history"]), workflowClone(previous))
			agent["execution_plan_history"] = history[max(0, len(history)-16):]
		}
		q.chatActivity(original["id"], newID(), kind, title, state)
	}
	agent["execution_plan"] = state
	delete(agent, "replan_request")
	delete(agent, "step_batch")
	delete(agent, "step_problem")
	delete(agent, "batch_continuation")
	delete(agent, "batch_verification")
	delete(agent, "batch_checkpoint")
	delete(agent, "batch_assessment_ready")
	if step := chatExecutionPlanCurrent(state); step != nil {
		agent["current_step"] = step["title"]
	}
	titles := []string{}
	for _, step := range workflowRecords(state["steps"]) {
		titles = append(titles, str(step, "title"))
	}
	q.exec(`UPDATE chat_requests SET agent_plan=$2 WHERE id=$1`, original["id"], workflowJSON(titles))
}

// chatAcceptedPlanSteps is the plan as the executor rule shapes it: a declared
// range becomes one assignment per object, a shared single-call step belongs
// to the parent, and stable inputs follow from the tool contracts.
func chatAcceptedPlanSteps(raw any, catalog []M) []M {
	return chatCompleteAgentBindings(chatSharedStepsAreParents(chatExpandPlanFanOut(workflowRecords(raw))), catalog)
}

// chatPlanStructureProblem is the executor rule a new plan breaks, if any.
func chatPlanStructureProblem(raw any, catalog []M) string {
	steps := workflowRecords(raw)
	if problem := chatPlanFanOutProblem(steps); problem != "" {
		return problem
	}
	if problem := chatPlanParentRowProblem(steps); problem != "" {
		return problem
	}
	steps = chatAcceptedPlanSteps(raw, catalog)
	if problem := chatCatalogParentCallsProblem(steps, catalog); problem != "" {
		return problem
	}
	for _, rule := range chatPlanExecutorRules {
		if problem := rule(steps, catalog); problem != "" {
			return problem
		}
	}
	return ""
}

func (q *request) chatExecutionPlanAccept(decision, agent, original, current M, catalog []M) string {
	if problem := q.chatRequiredSkillsProblem(agent); problem != "" {
		return problem
	}
	if _, supplied := decision["execution_plan"]; supplied {
		if problem := chatPlanFanOutProblem(workflowRecords(decision["execution_plan"])); problem != "" {
			return problem
		}
		steps := chatAcceptedPlanSteps(decision["execution_plan"], catalog)
		if problem := chatCatalogParentCallsProblem(steps, catalog); problem != "" {
			return problem
		}
		for _, rule := range chatPlanExecutorRules {
			problem := rule(steps, catalog)
			if problem == "" {
				continue
			}
			// A rule the model may overrule by insisting: the plan is returned
			// twice for the same rule, and the third time it is taken as written.
			returns := workflowRecords(agent["plan_structure_returns"])
			same := 0
			for _, r := range returns {
				if r["problem"] == problem {
					same++
				}
			}
			if strings.HasPrefix(problem, chatPlanBoundedProblemPrefix) {
				if same >= 2 {
					delete(agent, "plan_structure_returns")
					q.chatActivity(original["id"], newID(), "plan_structure", "План принят после двух возвратов: модель настаивает", M{"error": bounded(problem, 1500)})
					continue
				}
				agent["plan_structure_returns"] = append(returns, M{"problem": problem})
			}
			return problem
		}
		delete(agent, "plan_structure_returns")
		decision["execution_plan"] = steps
	}
	state, problem := chatExecutionPlanCandidate(decision, agent)
	if problem != "" {
		return problem
	}
	if len(state) == 0 {
		return "action=plan requires execution_plan"
	}
	understanding := chatRetainedUnderstanding(agent, current)
	if understanding == nil {
		understanding = obj(decision, "understanding")
	}
	if _, problem := chatReferencedContext(original["history"], understanding); problem != "" {
		return problem
	}
	// Calls of an unfinished batch keep running; their results become
	// observations and no longer complete a step of the replaced plan.
	agent["understanding"], agent["understanding_updates"] = understanding, hash(current["user_updates"])
	q.chatSaveTaskUnderstanding(original, understanding)
	q.chatExecutionPlanCommit(state, agent, original)
	delete(agent, "decision_error")
	chatResolveRejectedDecisions(agent)
	return ""
}

// Retire only an old, empty verification envelope for a core-rendered text
// reply. There are no dispatched or reused calls to settle or effects to infer.
func chatRetireLegacyReplyBatch(agent M) bool {
	batch := obj(agent, "step_batch")
	state := obj(agent, "execution_plan")
	step := chatExecutionPlanCurrent(state)
	if len(batch) == 0 || batch["step_id"] != step["id"] || batch["plan_revision"] != state["revision"] || obj(batch, "finish")["action"] != "verify" || len(stringsArray(batch["run_ids"])) > 0 || len(workflowRecords(batch["reused_reads"])) > 0 || num(batch, "invalid_calls") > 0 {
		return false
	}
	probe := workflowClone(agent)
	delete(probe, "step_batch")
	if !chatLegacyMarkdownReplyAssessment(probe) {
		return false
	}
	history := append(workflowRecords(agent["retired_reply_batches"]), workflowClone(batch))
	agent["retired_reply_batches"] = history[max(0, len(history)-3):]
	delete(agent, "step_batch")
	return true
}
