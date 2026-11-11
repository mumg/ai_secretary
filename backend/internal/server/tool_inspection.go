package server

import (
	"fmt"
	"strings"
)

type pluginToolInspection struct {
	ToolID     string   `json:"tool_id"`
	DataFields []string `json:"data_fields"`
}

func (q *request) chatToolInspectionProblem(component, args, env, run M) (problem string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if e, ok := recovered.(apiError); ok && e.Status < 500 {
				problem = e.Detail
			} else {
				panic(recovered)
			}
		}
	}()
	parameters, ref, mutation := q.chatContextPluginParameters(component, workflowClone(args), env, run)
	return q.workflowToolInspectionProblem(component, parameters, ref, env, run, mutation != nil)
}

// Evidence comes from completed host operations, never a planner's prose.
// Plugin-owned field names identify the content that must remain unchanged.
func (q *request) workflowToolInspectionProblem(component, parameters, contextRef, env, run M, patched bool) string {
	rule := obj(component, "requires_inspection")
	if len(rule) == 0 {
		return ""
	}
	inspector := str(rule, "tool_id")
	fields := stringsArray(rule["data_fields"])
	problem := fmt.Sprintf("Перед %s вызови %s для того же содержимого и context_revision и получи ok=true. Слова в плане и проверка input_schema не заменяют инспекцию. Исправления передавай инспектору через context_patch, затем используй возвращённую версию.", str(component, "id"), inspector)
	if patched || run["mode"] != "live" {
		return problem
	}
	join, scope, owner := "", "r.id=$1::uuid", run["id"]
	if str(run, "object_type") == "chat" {
		join, scope, owner = " JOIN chat_requests c ON c.id::text=r.object_id", "c.session_id=$1 AND r.object_type='chat'", q.previewSession(obj(env, "original"))
	}
	rows := q.wfRows(`SELECT s.state,s.operation,s.output FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id`+join+`
 WHERE `+scope+` AND r.mode='live'
 AND s.state IN ('COMPLETED','FAILED','WAITING_EFFECT') AND s.operation->>'component'=$2
 AND s.operation->>'digest'=$3
 ORDER BY s.updated_at DESC LIMIT 100`, owner, inspector, component["digest"])
	for _, row := range rows {
		op := obj(row, "operation")
		ref := obj(op, "context_ref")
		if len(contextRef) > 0 {
			if ref["id"] != contextRef["id"] || num(ref, "revision") != num(contextRef, "revision") {
				continue
			}
		} else if len(ref) > 0 {
			continue
		}
		if hash(pick(obj(op, "parameters"), fields...)) == hash(pick(parameters, fields...)) {
			if row["state"] == "COMPLETED" && boolean(obj(obj(obj(row, "output"), "context"), "tool_result"), "ok") {
				return ""
			}
			return problem
		}
	}
	return problem
}

func chatInspectionTools(catalog, available []M) []M {
	result := append([]M{}, available...)
	for _, tool := range available {
		id := str(obj(tool, "requires_inspection"), "tool_id")
		if id != "" && chatCatalogTool(result, id) == nil {
			if inspector := chatCatalogTool(catalog, id); inspector != nil {
				result = append(result, inspector)
			}
		}
	}
	return result
}

func qualifiedInspection(rule M, plugin string) M {
	if len(rule) == 0 {
		return nil
	}
	result := workflowClone(rule)
	if id := str(result, "tool_id"); !strings.Contains(id, ":") {
		result["tool_id"] = plugin + ":" + id
	}
	return result
}
