package server

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

const chatDecisionAttemptLimit = 3

// A rejected decision has not started any tool. Keep it addressable and its
// repair feedback in the persisted decision input, including across restarts.
func (q *request) chatRecordRejectedDecision(decision, agent, original M, problem string) {
	ref := q.chatStoreArtifact(original, "", "Отклонённое решение", M{"kind": chatArtifactKind, "decision": workflowClone(decision)})
	feedback := M{"class": "rejected_decision", "message": problem, "source_artifact": ref, "previous_response": workflowClone(decision),
		"decision":    pick(decision, "action", "execution_step_id"),
		"instruction": "Решение отклонено до исполнения: разбери previous_response вместе с message и исправь нарушение в текущем шаге. Сохрани принятый план и полученные результаты; отклонённое решение ничего не выполнило."}
	agent["decision_error"], agent["last_problem"] = feedback, problem
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_decision", "error": problem, "artifact": ref})
	q.chatActivity(original["id"], newID(), "decision_rejected", "Решение отклонено до исполнения", M{"error": problem, "source_artifact": ref})
	q.server.llmDebug.decisionRejected(original, decision, problem)
}

// A parsed but schema-invalid decision has not executed anything either.
func (q *request) chatRecordInvalidResponse(err error, agent, original M) bool {
	var failure *llmFailure
	if !errors.As(err, &failure) || failure.invalidDecision == nil {
		return false
	}
	decision := workflowClone(failure.invalidDecision)
	ref := q.chatStoreArtifact(original, "", "Отклонённое решение", M{"kind": chatArtifactKind, "decision": decision})
	feedback := M{"message": failure.Error(), "source_artifact": ref, "previous_response": decision,
		"decision":    pick(decision, "action", "execution_step_id"),
		"instruction": "Разбери previous_response вместе с message и исправь нарушение схемы в текущем шаге. Отклонённое решение не выполнялось. Сохрани принятый план и полученные результаты."}
	agent["decision_error"], agent["last_problem"] = feedback, failure.Error()
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_response", "error": failure.Error(), "artifact": ref})
	q.chatActivity(original["id"], newID(), "decision_response_rejected", "Ответ модели требует коррекции", pick(feedback, "message", "source_artifact", "decision", "instruction"))
	q.server.llmDebug.decisionRejected(original, decision, failure.Error())
	return true
}

// Report only instance paths and violated keywords, never echoed data values.
// Selecting the action branch avoids irrelevant errors from every alternative.
func chatDecisionResponseProblem(schema string, decision M) string {
	var definition M
	if json.Unmarshal(llmWireSchemas[schema], &definition) != nil {
		return ""
	}
	for _, branch := range workflowRecords(definition["anyOf"]) {
		if str(obj(obj(branch, "properties"), "action"), "const") == str(decision, "action") {
			definition = branch
			break
		}
	}
	compiled, err := workflowCompileSchema(definition)
	if err != nil {
		return ""
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(compiled.Validate(map[string]any(workflowClone(decision))), &invalid) {
		return ""
	}
	problems := []string{}
	for _, key := range stringsArray(definition["required"]) {
		if _, exists := decision[key]; !exists && len(problems) < 6 {
			problems = append(problems, "/"+key+" (required)")
		}
	}
	var collect func(*jsonschema.ValidationError)
	collect = func(e *jsonschema.ValidationError) {
		if len(problems) >= 6 {
			return
		}
		if extra, ok := e.ErrorKind.(*kind.AdditionalProperties); ok {
			for _, name := range extra.Properties {
				if len(problems) < 6 {
					problems = append(problems, "/"+strings.Join(append(append([]string{}, e.InstanceLocation...), name), "/")+" (additionalProperties)")
				}
			}
			return
		}
		if len(e.Causes) == 0 && !(len(e.InstanceLocation) == 0 && len(problems) > 0 && strings.Join(e.ErrorKind.KeywordPath(), "/") == "required") {
			problems = append(problems, "/"+strings.Join(e.InstanceLocation, "/")+" ("+strings.Join(e.ErrorKind.KeywordPath(), "/")+")")
		}
		for _, cause := range e.Causes {
			collect(cause)
		}
	}
	collect(invalid)
	return bounded(strings.Join(problems, "; "), 900)
}
