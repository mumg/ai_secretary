package server

import (
	"fmt"
	"sort"
	"strings"
)

// Search receipts are created only from a completed host tool result, never
// from values returned or modified by the JavaScript program.
func chatProgramRememberSearch(p M, toolID string, args M, result any, agents ...M) {
	if toolID != "core.tools.search" {
		return
	}
	query := strings.TrimSpace(str(args, "query"))
	if query == "" {
		return
	}
	if len(agents) > 0 {
		agents[0]["loaded"] = chatMergeTools(workflowRecords(obj(M{"result": result}, "result")["items"]), workflowRecords(agents[0]["loaded"]), 24)
	}
	contracts := M{}
	for _, tool := range workflowRecords(obj(M{"result": result}, "result")["items"]) {
		if id := str(tool, "id"); id != "" {
			contracts[id] = hash(tool)
		}
	}
	if p["discovered"] == nil {
		p["discovered"] = M{}
	}
	obj(p, "discovered")[hash(query)] = contracts
	if p["search_queries"] == nil {
		p["search_queries"] = M{}
	}
	obj(p, "search_queries")[hash(query)] = query
}

// Diagnose declaration failures without granting authorization. Matching the
// step alone is never enough to execute a dynamically discovered tool.
func chatProgramCallProblem(p, call, tool M) string {
	if problem := chatProgramContextReadProblem(p, call); problem != "" {
		return problem
	}
	id, step := str(call, "tool_id"), str(obj(call, "options"), "step_id")
	if problem := chatProgramSkillProblem(id); problem != "" {
		return problem
	}
	if tool == nil {
		return fmt.Sprintf("Инструмент %q отсутствует в текущем каталоге; получи актуальный контракт через tools.search.", id)
	}
	d := chatProgramDeclaration(p, call)
	if d == nil {
		for _, candidate := range workflowRecords(obj(p, "plan")["declarations"]) {
			if step == "" || str(candidate, "step_id") != step || str(candidate, "tool_query") == "" {
				continue
			}
			queries := []string{}
			for key, raw := range obj(p, "search_queries") {
				if str(obj(obj(p, "discovered"), key), id) != "" {
					queries = append(queries, fmt.Sprintf("%q", raw))
				}
			}
			sort.Strings(queries)
			return fmt.Sprintf("Шаг %q: инструмент %q не получен поиском с tool_query=%q. Запросы этой программы, вернувшие инструмент: [%s]. В новом плане используй одну и ту же строку в tools.search(query) и tool_query; сохрани явный step_id. Успешные действия уже сохранены и не требуют повторного выполнения.", step, id, str(candidate, "tool_query"), strings.Join(queries, ", "))
		}
		if id == "core.tools.search" {
			return fmt.Sprintf("Вызов tools.search не соответствует декларации: добавь отдельный шаг core.tools.search с max_calls для числа поисков и согласуй step_id=%q. Динамический tool_query не заменяет объявление самого поиска.", step)
		}
		return fmt.Sprintf("Вызов %q со step_id=%q не соответствует декларации. Проверь tool_id и явный step_id; для динамического шага сначала выполни tools.search с точным tool_query.", id, step)
	}
	if chatProgramEffects(tool, obj(call, "arguments")) && !boolean(d, "side_effects") {
		return fmt.Sprintf("Шаг %q вызывает изменяющий инструмент %q, но объявлен без side_effects=true. Исправь декларацию плана.", str(d, "step_id"), id)
	}
	return chatProgramDiscoveryProblem(p, d, tool)
}

func chatProgramSearchReceipt(p, declaration M, toolID string) string {
	query := strings.TrimSpace(str(declaration, "tool_query"))
	if query == "" {
		return ""
	}
	return str(obj(obj(p, "discovered"), hash(query)), toolID)
}

func chatProgramDiscoveryProblem(p, declaration, tool M) string {
	if str(declaration, "tool_query") == "" {
		return ""
	}
	if receipt := chatProgramSearchReceipt(p, declaration, str(tool, "id")); receipt == "" || receipt != hash(tool) {
		return "Контракт инструмента не получен поиском этой программы или изменился после поиска; повтори tools.search перед вызовом."
	}
	return ""
}
