package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArtifactPlannerCanSelectInstalledDraftTool(t *testing.T) {
	create := M{"id": "slides:create", "description": "Создаёт черновик редактируемых слайдов", "output_schema": M{"properties": M{"resource_id": M{"type": "string"}, "status": M{"const": "draft"}}}}
	update := workflowClone(create)
	update["id"] = "slides:update"
	update["input_schema"] = M{"properties": M{"resource_id": M{"type": "string"}}}
	input := M{"draft_tools": toolCatalogSummary(artifactDraftTools([]M{create, update}))}
	var schema M
	check(json.Unmarshal(generationSchema("ChatFileArtifactPlan", input), &schema))
	decision := M{"action": "use_tools", "tool_id": create["id"]}
	if problem := workflowSchemaProblem(schema, decision); problem != "" {
		t.Fatal("the model must be able to select the installed draft tool", problem)
	}
	parsed, err := parseLLMContent(string(workflowJSON(decision)), "ChatFileArtifactPlan")
	if err != nil || parsed["tool_id"] != create["id"] {
		t.Fatal("the selected draft tool must survive response parsing", err)
	}
	decision["tool_id"] = update["id"]
	if workflowSchemaProblem(schema, decision) == "" {
		t.Fatal("an edit tool must not be offered as a draft creator")
	}
}

func TestPlanKeepsModelSelectedScope(t *testing.T) {
	steps := []M{{"id": "verify", "title": "Проверить выбранный объект", "expected_result": "Результат проверки"}}
	state, problem := chatExecutionPlanCandidate(M{"execution_plan": steps}, M{"planned_slide_draft": M{"count": 10}})
	if problem != "" || hash(state["steps"]) != hash(steps) {
		t.Fatal("model plan was changed", state, problem)
	}
}

func TestArtifactPlannerCanPrepareLinkedContext(t *testing.T) {
	decision := M{"action": "prepare_context", "calls": []M{{"tool_id": "core.links.read", "arguments": M{"kind": "result", "id": "00000000-0000-4000-8000-000000000001"}}}}
	if _, err := parseLLMContent(string(workflowJSON(decision)), "ChatFileArtifactPlan"); err != nil {
		t.Fatal("artifact response parser rejects core evidence reading", err)
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatFileArtifactPlan", M{}), &schema))
	if problem := workflowSchemaProblem(schema, decision); problem != "" {
		t.Fatal("artifact generation schema rejects core evidence reading", problem)
	}
	plan := M{"action": "plan", "goal": "Учебный ADR", "title": "Учебный ADR", "filename": "adr.md", "source_artifact_id": nil, "final_media_type": "text/markdown", "steps": []M{{"kind": "generate", "operation": "generate", "goal": "Заполнить ADR", "query": "", "input": "none", "format": "text", "media_type": "text/markdown"}}}
	if problem := workflowSchemaProblem(schema, plan); problem != "" {
		t.Fatal("wire schema cannot select an explicit artifact plan", problem)
	}
	if _, err := parseLLMContent(string(workflowJSON(plan)), "ChatFileArtifactPlan"); err != nil {
		t.Fatal("parser rejects an explicit artifact plan", err)
	}
	invalid := workflowClone(plan)
	steps := workflowRecords(invalid["steps"])
	steps[0]["kind"] = "tool"
	invalid["steps"] = steps
	if workflowValidateSchema(schema, invalid) {
		t.Fatal("wire schema permits tool/generate contradiction")
	}
	steps[0]["operation"] = "transform"
	if workflowValidateSchema(schema, invalid) {
		t.Fatal("wire schema permits transforming a missing input artifact")
	}
	calls := workflowRecords(decision["calls"])
	obj(calls[0], "arguments")["kind"] = "invented"
	decision["calls"] = calls
	if workflowValidateSchema(schema, decision) {
		t.Fatal("artifact preparation ignores the reader contract")
	}
}

func TestArtifactPlannerReadsLinkedMeetingBeforePlanning(t *testing.T) {
	s := testServer(t)
	task, _ := chatLinkedMeetingFixture(t, s)
	turn := chatContextFixture(t, s, "", "Проанализируй связанные итоги встречи и сформулируй ADR.", false)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		if len(workflowRecords(input["context_preparation"])) == 0 {
			cards := workflowRecords(obj(obj(input, "object_context"), "data")["related_context"])
			if len(cards) != 1 {
				t.Error("artifact planner lost linked cards")
				return M{}
			}
			return M{"action": "prepare_context", "calls": []M{obj(cards[0], "read")}}
		}
		if !strings.Contains(string(workflowJSON(input["context_preparation"])), "пилот запускаем на трёх") {
			t.Error("prepared evidence missing from the resumed planner")
		}
		return M{"goal": "Сформулировать ADR по прочитанным итогам", "title": "Учебный ADR", "filename": "adr.md", "source_artifact_id": nil, "final_media_type": "text/markdown", "steps": []M{
			{"kind": "generate", "operation": "generate", "goal": "Заполнить ADR по фактам", "query": "", "input": "none", "format": "text", "media_type": "text/markdown"},
			{"kind": "tool", "operation": "show", "goal": "Показать ADR", "query": "Показать читаемый текст", "input": "document", "format": "text", "media_type": "text/plain"},
		}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		turn["object_context"] = q.chatScopedObjectPage("task", str(task, "id"), turn, 0, 30)
		state := M{"phase": "plan"}
		env := M{"original": turn, "context": M{"artifact_pipeline": state}}
		for range 2 {
			q.workflowChatArtifact(workflowNode{}, env, M{"id": newID()}, M{})
		}
		if calls != 2 || state["phase"] != "execute" || len(workflowRecords(state["context_preparation"])) != 1 {
			t.Fatal("context preparation did not resume the artifact planner", calls, state["phase"], state["failure"])
		}
		if num(q.one("SELECT count(*) n FROM chat_artifact_revisions WHERE request_id=$1", turn["id"]), "n") != 0 {
			t.Fatal("planning performed content generation before evidence was ready")
		}
	})
}

func TestMTSADRRequiredResourcesReadBeforeArtifactPlanning(t *testing.T) {
	s := testServer(t)
	files := map[string][]byte{
		"SKILL.md": []byte(`---
name: mts-arch-adr
description: Synthetic architecture decision record method
metadata:
  secretary:
    required_resources:
      - assets/adr-template.md
      - references/classification.md
      - references/metadata.md
---
Read the declared resources before drafting the decision record.
`),
		"assets/adr-template.md":       []byte("# Synthetic decision template\n"),
		"references/classification.md": []byte("# Synthetic classification\n"),
		"references/metadata.md":       []byte("# Synthetic metadata guide\n"),
	}
	installSkill(t, s, skillArchive(t, files), "", 201)
	turn := chatContextFixture(t, s, "", "Сформулируй ADR по итогам учебной встречи", false)
	artifactTestJob(t, s, func(q *request) {
		state := M{}
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "mts-arch-adr"}}, state, turn)
		if problem != "" {
			t.Fatal(problem)
		}
		chatRememberSkill(state, loaded)
		if problem := q.chatPrepareRequiredSkillResources(state, turn); problem != "" {
			t.Fatal(problem)
		}
		if len(workflowRecords(state["skill_resource_refs"])) != 3 {
			t.Fatal("MTS ADR template, classification and metadata guide are not read before planning")
		}
	})
}

func TestArtifactGenerationRetainsLinkedMeetingEvidence(t *testing.T) {
	s := testServer(t)
	task, result := chatLinkedMeetingFixture(t, s)
	turn := chatContextFixture(t, s, "", "Проанализируй связанные итоги встречи и сформулируй ADR.", false)
	state := M{"plan": M{"filename": "adr.md", "title": "Учебный ADR"}}
	seen := false
	chatWorkflowModel(t, s, func(input M) any {
		seen = strings.Contains(string(workflowJSON(input)), "пилот запускаем на трёх учебных складах")
		return "# ADR: Учебный пилот\n\n## Решение\nЗапустить пилот на трёх учебных складах."
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		turn["object_context"] = q.chatScopedObjectPage("task", str(task, "id"), turn, 0, 30)
		q.chatPrepareContext(M{"calls": []M{contextEntityReadCall("result", str(result, "id"))}}, state, turn)
		if problem := q.artifactPipelineGenerate(turn, state, M{"kind": "generate", "format": "text", "media_type": "text/markdown"}); problem != "" {
			t.Fatal(problem)
		}
		if !seen {
			t.Fatal("artifact generator lost the task and the linked meeting decision already read by the chat")
		}
	})
}

func TestArtifactLinkedReadCompletenessTracksSourceRevision(t *testing.T) {
	s := testServer(t)
	task, result := chatLinkedMeetingFixture(t, s)
	turn := chatContextFixture(t, s, "", "Сформулируй ADR по связанным итогам", false)
	artifactTestJob(t, s, func(q *request) {
		turn["object_context"] = q.chatScopedObjectPage("task", str(task, "id"), turn, 0, 30)
		state := M{}
		q.chatPrepareContext(M{"calls": []M{contextEntityReadCall("result", str(result, "id"))}}, state, turn)
		input := M{}
		q.artifactPipelineEvidence(turn, state, input)
		cards := workflowRecords(obj(obj(input, "object_context"), "data")["related_context"])
		if len(cards) != 1 || !boolean(cards[0], "read_complete") || cards[0]["truncated"] != nil {
			t.Fatal("full read is hidden by a stale excerpt flag")
		}
		q.update("meeting_results", result["id"], M{"decisions": []string{"Обновлено: пять складов."}})
		q.artifactPipelineEvidence(turn, state, input)
		cards = workflowRecords(obj(obj(input, "object_context"), "data")["related_context"])
		if boolean(cards[0], "read_complete") || !boolean(cards[0], "truncated") {
			t.Fatal("old full read incorrectly covers changed meeting results")
		}
	})
}

func TestArtifactCompletionRejectsReusedEmptyTemplate(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Проанализируй связанные итоги встречи и сформулируй ADR.", false)
	reviews := 0
	chatWorkflowModel(t, s, func(M) any { t.Error("unexpected model phase"); return nil }, nil, func(input M) any {
		reviews++
		return M{"faithful": false, "issues": []string{"Шаблон не заполнен: решение по итогам встречи отсутствует"}, "permissions": []string{}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "adr-draft.md"}, []byte("---\ntitle: null\n---\n# ADR: —\n## Решение\nФормулировка принятого выбора: «Используем …»."), nil, true, "text/markdown")
		doc := q.artifactPublish(turn, "", 0, "Учебный черновик ADR", "text/markdown", file, nil, nil, nil, nil)
		state := M{"phase": "finish", "document": doc, "shown": true, "delivery": M{"kind": "text", "source_ref": pick(doc, "id", "revision")}, "plan": M{"final_media_type": "text/markdown"}}
		env := M{"original": turn, "context": M{"artifact_pipeline": state}}
		status, _ := q.workflowChatArtifact(workflowNode{}, env, M{"id": newID()}, M{})
		if status == "COMPLETED" || reviews == 0 {
			t.Fatal("a saved empty template was accepted as the completed analysis without a content review")
		}
	})
}
