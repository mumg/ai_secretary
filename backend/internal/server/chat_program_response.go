package server

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

const chatProgramStaticAttemptLimit = 3

// The repair model needs the answer that failed, including its program and
// declarations. Generated document bodies are already saved separately and
// remain available through program_artifacts instead of being copied again.
func chatProgramRepairResponse(decision M) M {
	response := workflowClone(decision)
	delete(response, "artifacts")
	return response
}

// Syntax and declaration rejections have not executed any tools. Keep their
// source addressable and their repair feedback in the persisted decision input,
// just like schema rejections, including across a worker restart or continuation.
func (q *request) chatProgramRecordStaticRejection(decision, agent, original M, problem string) {
	ref := q.chatProgramStoreArtifact(original, "", "Отклонённый исходник программы", M{"kind": chatProgramArtifactKind, "decision": pick(decision, "program", "declarations", "assertions", "call_budget", "execution_step_id", "execution_plan", "replan_reason", "understanding", "mode")})
	feedback := M{"class": "static_program", "message": problem, "source_artifact": ref, "previous_response": chatProgramRepairResponse(decision),
		"decision":    pick(decision, "action", "mode", "execution_step_id", "call_budget"),
		"instruction": "Программа отклонена до исполнения: разбери previous_response вместе с message и исправь синтаксис, декларации и проверки текущего шага. Каждый step_id должен быть уникальным и совпадать с вызовом. Исходное решение доступно по source_artifact, path=/decision. Чтение навыков и справочников выполняй через action=prepare_skills, включая запросы, ошибочно помещённые в tools.parallel. Сохрани принятый план, готовые артефакты и успешные вызовы; отклонённая программа ничего не выполнила."}
	agent["decision_error"], agent["last_problem"] = feedback, problem
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_program", "error": problem, "artifact": ref})
	q.chatActivity(original["id"], newID(), "program_static_rejected", "Программа отклонена до исполнения", M{"error": problem, "source_artifact": ref, "class": feedback["class"]})
	q.server.llmDebug.programRejected(original, decision, ref, problem)
}

// Report only instance paths and violated keywords, never echoed data values.
// Selecting the action branch avoids irrelevant errors from every alternative.
func chatProgramResponseProblem(schema string, decision M) string {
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

// A parsed but invalid decision has not executed anything. Preserve any valid
// generated artifacts before asking the model to repair the same plan step.
func (q *request) chatProgramRecordInvalidResponse(err error, agent, original M) bool {
	var failure *llmFailure
	if !errors.As(err, &failure) || failure.invalidDecision == nil {
		return false
	}
	decision, problem := q.chatProgramSaveGeneratedArtifacts(failure.invalidDecision, agent, original)
	message := failure.Error()
	if problem != "" {
		message += "; artifacts: " + problem
		decision = workflowClone(failure.invalidDecision)
		delete(decision, "artifacts")
	}
	ref := q.chatProgramStoreArtifact(original, "", "Отклонённое решение программы", M{"kind": chatProgramArtifactKind, "decision": decision})
	feedback := M{"message": message, "source_artifact": ref, "previous_response": chatProgramRepairResponse(decision),
		"decision":    pick(decision, "action", "mode", "execution_step_id", "call_budget"),
		"instruction": "Разбери previous_response вместе с message и исправь нарушение схемы в текущем шаге. Отклонённая программа не выполнялась. Сохрани принятый план и готовые артефакты; не генерируй их повторно. Источник решения доступен в source_artifact по пути /decision."}
	agent["decision_error"], agent["last_problem"] = feedback, message
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "invalid_program_response", "error": message, "artifact": ref})
	q.chatActivity(original["id"], newID(), "program_response_rejected", "Ответ программы требует коррекции", pick(feedback, "message", "source_artifact", "decision", "instruction"))
	q.server.llmDebug.programRejected(original, decision, ref, message)
	return true
}

// The model's projection is bounded; the complete return stays in the artifact.
func chatProgramModelProjection(value any, artifact M) any {
	if len(workflowJSON(value)) <= 8000 {
		return value
	}
	ref := workflowClone(artifact)
	ref["path"] = "/result/model_output"
	obj(obj(ref, "reader"), "arguments")["path"] = "/result/model_output"
	out := M{"truncated": true, "bytes": len(workflowJSON(value)), "artifact": ref, "structure": chatProgramResultStructure(value), "instruction": "Полный model_output сохранён. При необходимости прочитай нужные поля через core.chat_context.read с id, revision и path ссылки; верни ограниченную выборку для донасыщения текущего шага."}
	if m, ok := value.(map[string]any); ok {
		out["summary"] = bounded(str(M(m), "summary"), 250)
	}
	if len(workflowJSON(out)) > 8000 {
		delete(out, "summary")
	}
	if len(workflowJSON(out)) > 8000 {
		out["structure"] = M{"type": "object", "truncated": true}
	}
	return out
}
