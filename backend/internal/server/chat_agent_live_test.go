//go:build live_llm

package server

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// Synthetic archive: the budget message never uses the word from the question.
func liveSemanticArchive(t *testing.T, s *Server) {
	t.Helper()
	queueToolSource(t, s, "synthetic-live-archive")
	policyJob(t, s, func(q *request) {
		for _, row := range [][4]string{
			{"live-budget", "Смета пилота KITE-731", "Коллеги, смета пилота KITE-731 утверждена: 30 ячеек, срок 12 дней.", "смета пилота kite-731 утверждена 30 ячеек срок 12 дней"},
			{"live-vacation", "График отпусков", "График отпусков на лето согласован.", "график отпусков согласован"},
			{"live-office", "Переезд офиса", "Переезд офиса переносится на следующий квартал.", "переезд офиса перенос"},
		} {
			q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,author,participants,raw_headers,occurred_at,content_hash,analysis_state,semantic_summary,semantic_index)
 VALUES(gen_random_uuid(),'synthetic-live-archive','imap',$1::text,'email','INCOMING',$2::text,$3::text,'Синтетический Автор <author@example.test>','[]','{}',now()-interval '2 days',$1::text,'COMPLETED',$4::text,$4::text)`, row[0], row[1], row[2], row[3])
		}
	})
	for i := 0; i < 5 && s.processEventEmbeddings(context.Background()); i++ {
	}
	policyJob(t, s, func(q *request) {
		if n := num(q.one(`SELECT count(*) AS n FROM communication_event_embeddings WHERE embedding IS NOT NULL`), "n"); n != 3 {
			t.Fatal("synthetic archive was not indexed", n)
		}
	})
}

func TestLiveChatAgentFindsArchiveMessageByMeaning(t *testing.T) {
	var calls atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &calls)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := livePreviewServer(t)
	liveSemanticArchive(t, s)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Проверить финансирование пилота"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	row := livePreviewTurn(t, s, str(session, "id"), "Найди в архиве письма о финансировании этого пилота и кратко перескажи, что в них сказано. Ничего не создавай и не отправляй.")
	answer := str(row, "answer")
	if !strings.Contains(answer, "KITE-731") && !strings.Contains(answer, "30") {
		t.Fatal("connected model did not use the message found by meaning", answer)
	}
	searched, effects := false, 0
	policyJob(t, s, func(q *request) {
		for _, activity := range q.rows("SELECT kind,details FROM chat_activity WHERE request_id=$1 ORDER BY id", row["id"]) {
			details := obj(activity, "details")
			if activity["kind"] == "result" && details["tool_id"] == "core.archive.search" && strings.Contains(string(workflowJSON(details["result"])), "График отпусков") {
				t.Error("unrelated message was returned by the archive search")
			}
			if activity["kind"] == "tool" {
				searched = searched || details["tool_id"] == "core.archive.search"
				for _, tool := range q.toolCatalog() {
					if tool["id"] == details["tool_id"] && boolean(tool, "side_effects") {
						effects++
					}
				}
			}
			if activity["kind"] == "completed" {
				t.Logf("LIVE METRICS %s", workflowJSON(details))
			}
		}
	})
	if !searched {
		t.Fatal("agent did not search the archive")
	}
	if effects != 0 {
		t.Fatal("read-only request started external actions", effects)
	}
}

func TestLiveArchiveQuestionUsesSemanticCandidates(t *testing.T) {
	var calls atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &calls)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := livePreviewServer(t)
	liveSemanticArchive(t, s)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"all_projects": true}, 201).(map[string]any))
	row := livePreviewTurn(t, s, str(session, "id"), "Что писали про финансирование пилота?")
	if answer := str(row, "answer"); !strings.Contains(answer, "KITE-731") && !strings.Contains(answer, "30") {
		t.Fatal("archive answer missed the message found by meaning", answer)
	}
}

// Exercise the planner at the point where the relevant contracts and inventory
// are available. The user messages contain no hints about delegation.
func TestLiveModelPlansScopedAgents(t *testing.T) {
	s := livePreviewServer(t)
	liveLLMWireTrace(t, s)
	for _, tc := range []struct {
		name, query string
		tools       []string
		facts       M
		objects     int
	}{
		{"deck", "Оформи материал в презентацию из десяти слайдов и покажи готовую презентацию.", []string{"office:create_presentation", "office:inspect_presentation_slide", "office:get_presentation_slide", "office:put_presentation_slide", "office:preview_presentation"}, M{"material": "Этапы учебного проекта: цель, команда, требования, прототип, тестирование, пилот, обучение, запуск, поддержка, итоги."}, 10},
		{"single", "На первом слайде перенеси подпись в правый нижний угол и покажи результат.", []string{"office:inspect_presentation_slide", "office:get_presentation_slide", "office:put_presentation_slide", "office:preview_presentation"}, M{"resource_id": "00000000-0000-4000-8000-000000000001", "slides_count": 10}, 0},
		{"products", "Собери техстек всех продуктов и укажи источники.", []string{"core.knowledge.list", "core.knowledge.read", "core.knowledge.extract"}, M{"inventory": []M{{"product": "Лазурь", "documents": []string{"Архитектура Лазури", "Эксплуатация Лазури"}}, {"product": "Янтарь", "documents": []string{"Платформа Янтаря", "Сервисы Янтаря"}}, {"product": "Гранит", "documents": []string{"Сервисы Гранита", "Хранилище Гранита"}}}}, 0},
		{"jira", "Прикрепи схему.drawio и схему.png к задаче DEMO-17 и переведи её в «Готово к проверке».", []string{"jira:jira_issue_get", "jira:jira_issue_attach", "jira:jira_issue_transitions", "jira:jira_issue_transition"}, M{
			"issue":                 M{"key": "DEMO-17", "status": "Открыто"},
			"available_transitions": []M{{"id": "21", "to": "В работе"}, {"id": "41", "to": "В ожидании"}},
			"files":                 []M{{"name": "схема.drawio", "file_id": "00000000-0000-4000-8000-000000000001"}, {"name": "схема.png", "file_id": "00000000-0000-4000-8000-000000000002"}},
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policyJob(t, s, func(q *request) {
				catalog := q.toolCatalog()
				// The office contracts as the acceptance sees them: the tool
				// schemas give an assignment its stable inputs.
				var office []M
				raw, err := os.ReadFile("../../../plugins/office/tools.json")
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(raw, &office); err != nil {
					t.Fatal(err)
				}
				for _, tool := range office {
					tool["id"] = "office:" + str(tool, "id")
				}
				catalog = append(catalog, office...)
				if tc.name == "jira" {
					raw, err := os.ReadFile("../../../plugins/jira/tools.json")
					if err != nil {
						t.Fatal(err)
					}
					var jira []M
					if err := json.Unmarshal(raw, &jira); err != nil {
						t.Fatal(err)
					}
					for _, tool := range jira {
						tool["id"] = "jira:" + str(tool, "id")
					}
					catalog = append(catalog, jira...)
				}
				var tools []M
				for _, id := range tc.tools {
					tool := chatCatalogTool(catalog, id)
					if tool == nil {
						t.Fatal("missing contract", id)
					}
					tools = append(tools, chatToolSummary(tool))
				}
				input := M{"user_request": tc.query, "pipeline_phase": "planning", "planning_question": chatPlanningQuestion, "tools": tools, "context_preparation": []M{tc.facts}}
				agent, original := M{}, M{"query": tc.query}
				input["available_skills"] = q.chatSkillCandidates(original, tc.query, 8)
				var decision M
				returns := 0
				for round := 0; round < 8; round++ {
					input["active_skills"] = q.chatActiveSkills(agent)
					input["skill_preparation"] = agent["skill_preparation"]
					choice, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Reasoning: true, Prompt: chatPipelinePrompt("planning", input), Input: input})
					if err != nil {
						t.Fatal(err)
					}
					decision = choice
					switch choice["action"] {
					case "prepare_skills":
						q.chatPrepareSkills(choice, agent, original)
						chatPreparationRound(agent)
						if reason := str(agent, "preparation_closed"); reason != "" {
							input["preparation_closed"] = reason
						}
						continue
					case "prepare_context":
						q.chatPrepareContext(choice, agent, original)
						input["context_preparation"] = append([]M{tc.facts}, workflowRecords(agent["context_preparation"])...)
						chatPreparationRound(agent)
						if reason := str(agent, "preparation_closed"); reason != "" {
							input["preparation_closed"] = reason
						}
						continue
					}
					// As at acceptance: a shared single-call step belongs to the
					// parent, and stable inputs follow from the tool contracts.
					if problem := liveReturnedPlan(decision, catalog, tc.objects); problem != "" && returns < 2 {
						returns++
						liveReturnPlan(input, problem)
						continue
					}
					break
				}
				steps := workflowRecords(decision["execution_plan"])
				t.Logf("Model decision: %s", workflowJSON(decision))
				agents := 0
				attachments, transition := false, false
				for _, step := range steps {
					if agent := obj(step, "agent"); len(agent) > 0 {
						agents++
						ids := stringsArray(agent["tool_ids"])
						for _, id := range ids {
							if chatCatalogTool(tools, id) == nil {
								t.Errorf("unknown delegated tool %s", id)
							}
						}
						attach := slices.Contains(ids, "jira:jira_issue_attach")
						change := slices.Contains(ids, "jira:jira_issue_transition")
						attachments = attachments || attach && !change
						transition = transition || change && !attach && slices.Contains(ids, "jira:jira_issue_transitions") && slices.Contains(ids, "jira:jira_issue_get")
					}
				}
				if len(steps) == 0 || (tc.name == "deck" && agents != 10) || (tc.name == "single" && agents > 1) || (tc.name == "products" && agents == 0) {
					t.Errorf("unexpected decomposition: %d steps, %d agents", len(steps), agents)
				}
				if tc.name == "deck" && !t.Failed() {
					if len(steps) != 12 || len(obj(steps[0], "agent")) > 0 || len(obj(steps[11], "agent")) > 0 {
						t.Fatal("expected one shared draft, ten scoped agents, and one final preview")
					}
					for _, step := range steps[1:11] {
						if !slices.Contains(stringsArray(obj(step, "agent")["source_step_ids"]), str(steps[0], "id")) {
							t.Errorf("agent %s is missing the shared draft reference", str(step, "id"))
						}
					}
				}
				if tc.name == "jira" && (!attachments || !transition) {
					t.Errorf("expected separate agents for attachments and status transition, got %d agents", agents)
				}
			})
		})
	}
}

func TestLiveDelegatedModelUsesEvidence(t *testing.T) {
	s := livePreviewServer(t)
	liveLLMWireTrace(t, s)
	policyJob(t, s, func(q *request) {
		catalog := q.toolCatalog()
		const inspect = "office:inspect_presentation_slide"
		const read = "office:get_presentation_slide"
		const write = "office:put_presentation_slide"
		var tools []M
		for _, id := range []string{inspect, read, write} {
			tools = append(tools, chatCatalogTool(catalog, id))
		}
		resource := "00000000-0000-4000-8000-000000000001"
		input := M{"parent_goal": "Проверить и привести в порядок учебную презентацию, затем показать её.",
			"goal":       "Слайд 2 прошёл проверку геометрии. Если исправление невозможно, укажи подтверждённую причину и оставшиеся ошибки.",
			"assignment": "Проверить и при необходимости исправить слайд 2", "briefing": "Только слайд 2 черновика " + resource,
			"tools": toolCatalogSummary(tools)}
		evidence := []M{{"status": "COMPLETED", "tool_id": "office:create_presentation", "result": M{"resource_id": resource, "slides_count": 10, "status": "draft"}}}
		for index, expected := range []string{inspect, read, write, inspect, ""} {
			input["evidence"] = evidence
			answer, err := q.analysisValue(AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_plan", Schema: "ChatAgentPlan", Prompt: chatAgentPlanningPrompt, Input: input})
			if err != nil {
				t.Fatal(err)
			}
			ops := stringsArray(answer["steps"])
			t.Logf("Evidence checkpoint %d: %s", index, workflowJSON(answer))
			if expected == "" {
				if len(ops) != 0 || !boolean(answer, "complete") {
					t.Fatal("successful verification should finish the assignment")
				}
				break
			}
			if len(ops) == 0 || ops[0] != expected {
				t.Fatalf("next operation %v, expected %s", ops, expected)
			}
			result := M{"resource_id": resource, "slide_number": 2}
			switch index {
			case 0:
				result["ok"], result["errors"] = false, []M{{"path": "/blocks/0", "message": "Text is outside the canvas"}}
			case 1:
				result["slide_revision"], result["slide"] = 1, M{"title": "Пилот", "blocks": []M{{"type": "text", "text": "Пилот", "box": []float64{14, 1, 3, 1}}}}
			case 2:
				result["inspection_required"] = true
			case 3:
				result["ok"], result["errors"] = true, []M{}
			}
			args := M{"resource_id": resource, "slide_number": 2}
			if expected == write {
				args["slide_revision"] = 1
				args["slide"] = M{"title": "Пилот", "blocks": []M{{"type": "text", "text": "Пилот", "box": []float64{1, 1, 3, 1}}}}
			}
			evidence = append(evidence, M{"status": "COMPLETED", "tool_id": expected, "arguments": args, "result": result})
			input["previous_plan"], input["previous_instruction"] = ops, answer["instruction"]
		}
	})
}
