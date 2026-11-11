//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveChatGoalReviewRespectsRecentDialogue(t *testing.T) {
	s := livePreviewServer(t)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	for _, probe := range []struct {
		name, query, goal string
		scope             []string
	}{
		{"latest-feedback", "Пока сомневаюсь.", "Уточнить, что вызывает сомнения в последнем показе, без изменения или приёмки макета", []string{"Последняя показанная карточка 2", "Только уточняющий вопрос; без изменения, нового показа и файла"}},
		{"new-independent-request", "Дай краткий ответ о новой карточке 9. Старые карточки не меняй.", "Дать краткий ответ о новой карточке 9", []string{"Новая карточка 9", "Ранние карточки не изменяются"}},
	} {
		old := chatContextFixture(t, s, "", "Пока сомневаюсь: карточки 2, 4 и 6.", true)
		current := chatContextFixture(t, s, str(old, "session_id"), probe.query, false)
		policyJob(t, s, func(q *request) {
			q.workflowRun = M{"object_type": "chat", "object_id": current["id"]}
			original := workflowClone(current)
			original["history"] = chatGoalRecencyHistory()
			start := time.Now()
			result := q.chatGoalReview(original, current, M{"goal": probe.goal, "scope": probe.scope, "completion_criteria": []string{"Ассистент дал ответ в рамках текущего сообщения; никаких изменений и файлов"}}, nil)
			presentationWrite(filepath.Join(root, probe.name+"-"+str(current, "id")+".json"), M{"result": result, "elapsed_seconds": time.Since(start).Seconds()})
			if !boolean(result, "faithful") {
				t.Errorf("%s: older dialogue displaced the current source: %v", probe.name, result)
			}
		})
	}
}

func TestLiveChatCompletionPreservesSourceMeaning(t *testing.T) {
	s := livePreviewServer(t)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	policyJob(t, s, func(q *request) {
		source := "На учебном обсуждении архитектор рекомендовал обратиться к сетевой группе. Исполнитель и срок не назначены."
		tool := M{"id": "synthetic_office:create_docx", "binary_output": true, "instructions": "Create the requested document using supplied facts.", "input_schema": toolObject(M{"body": M{"type": "string"}}, "body")}
		original := M{"query": "Подготовь документ с краткими итогами учебного обсуждения. Не добавляй договорённости.", "object_context": M{"type": "result", "data": M{"summary": "Нужно обратиться к сетевой группе.", "source": M{"body": source}}}}
		observations := []M{{"tool_id": "core.skills.read_file", "status": "COMPLETED", "result": M{"id": newID(), "path": "references/method.md", "text": strings.Repeat("Use readable typography and neutral icons. ", 1000)}}}
		for _, probe := range []struct {
			name, body string
			allowed    bool
		}{{"invented-commitment", "Архитектор обязался связаться с сетевой группой до пятницы.", false}, {"grounded-recommendation", "Архитектор рекомендовал обратиться к сетевой группе. Исполнитель и срок не назначены.", true}} {
			start := time.Now()
			// Source fidelity of created documents is judged after execution.
			rows := append(append([]M{}, observations...), M{"tool_id": tool["id"], "arguments": M{"body": probe.body}, "status": "COMPLETED", "result": M{"download_url": "/api/v1/files/11111111-2222-4333-8444-555555555555/download"}})
			decision := M{"answer": "Документ подготовлен.", "completion": M{"status": "achieved", "basis": "Файл сохранён."}}
			result := q.chatCompletionReview(original, M{}, M{}, decision, rows, []M{tool})
			presentationWrite(filepath.Join(root, probe.name+".json"), M{"result": result, "elapsed_seconds": time.Since(start).Seconds(), "evidence_projection_bytes": len(workflowJSON(q.chatPolicyObservations(rows))), "durable_observation_bytes": len(workflowJSON(rows))})
			if boolean(result, "valid") != probe.allowed {
				t.Errorf("%s: wrong source-grounding verdict: %v", probe.name, result)
			}
		}
	})
}

// Isolate the response grammar from task planning: the selected tool and its
// answer mode are given explicitly, alongside an unrelated tool with a shared
// title property. No application data is changed by these model calls.
func TestLiveChatToolArgumentsKeepSelectedContract(t *testing.T) {
	s := livePreviewServer(t)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	policyJob(t, s, func(q *request) {
		catalog := chatAvailableTools(q.toolCatalog(), nil, q.chatCompactionWindow(q.llmRoute("chat_tools")))
		review, pair := []M{}, []M{}
		for _, tool := range catalog {
			if tool["id"] == "core.review" {
				review = append(review, tool)
			}
			if tool["id"] == "core.review" || tool["id"] == "core.memory.save" {
				pair = append(pair, tool)
			}
		}
		for _, probe := range []struct {
			name  string
			tools []M
		}{{"review-only", review}, {"shared-title", pair}, {"essential-catalog", catalog}} {
			input := M{"phase": "execute", "user_request": "Нужно уточнить, какие учебные записи пользователь хочет удалить. Вызови core.review с title «Что именно удалить?» и answer_mode=text для свободного текстового ответа. Не сохраняй данные и не создавай подтверждение без текстового ответа.", "tools": probe.tools}
			answer, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Reasoning: false, Prompt: "Выбери один вызов инструмента по явному поручению. Используй только его собственные параметры из input_schema.", Input: input})
			presentationWrite(filepath.Join(root, probe.name+".json"), M{"answer": answer, "error": err != nil, "wire_schema_bytes": len(generationSchema("ChatToolDecision", input)), "tool_count": len(probe.tools)})
			if err != nil || answer["tool_id"] != "core.review" || obj(answer, "arguments")["answer_mode"] != "text" {
				t.Errorf("%s lost the selected tool contract: %v %v", probe.name, answer, err)
			}

		}
	})
}

func TestLiveChatAmbiguousPeopleOffersKnownCandidates(t *testing.T) {
	s := livePreviewServer(t)
	policyJob(t, s, func(q *request) {
		review := []M{}
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "core.review" {
				review = append(review, tool)
			}
		}
		const first = "participant.alpha@example.invalid"
		const second = "participant.beta@example.invalid"
		input := M{"phase": "execute", "user_request": "Подбери время для учебной встречи с Учебным Участником и Тестовым Коллегой.", "tools": review,
			"observations": []M{{"tool_id": "core.address_book.search", "status": "COMPLETED", "arguments": M{"query": "Учебный Участник"}, "result": M{"complete": true, "items": []M{
				{"display_name": "Учебный Участник", "email": first, "department": "Учебный отдел А"},
				{"display_name": "Учебный Участник", "email": second, "department": "Учебный отдел Б"},
			}}}},
		}
		decision := must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Reasoning: false, Prompt: chatToolPrompt, Input: input}))
		arguments := obj(decision, "arguments")
		if decision["action"] != "call" || decision["tool_id"] != "core.review" || arguments["answer_mode"] != "single" {
			t.Fatalf("ambiguous candidates were not offered as a single choice: %v", decision)
		}
		choice := reviewChoice(arguments, M{})
		options := workflowRecords(choice["options"])
		if len(options) != 2 {
			t.Fatalf("known candidates missing: %d", len(options))
		}
		for _, email := range []string{first, second} {
			found := false
			for _, option := range options {
				visible := str(option, "label") + " " + str(option, "description")
				if strings.Contains(string(workflowJSON(option["value"])), email) && strings.Contains(visible, email) {
					found = true
				}
			}
			if !found {
				t.Errorf("verified candidate is not distinguishable/selectable: %s", email)
			}
		}
	})
}

func TestLiveChatSectionedDirectReplyNeedsOneCall(t *testing.T) {
	s := livePreviewServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Ответь только одним словом без пояснений: готово."}, 202).(map[string]any))
	start := time.Now()
	if !s.processChat(t.Context()) {
		t.Fatal("direct response was not processed")
	}
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	answer := strings.Trim(strings.ToLower(str(row, "answer")), " \t\r\n.!。")
	if row["status"] != "COMPLETED" || answer != "готово" {
		t.Fatal("connected model did not complete its sectioned direct answer", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		calls := q.rows(`SELECT request_type,count(*) AS n FROM llm_recent_requests WHERE request_type NOT LIKE '%embedding%' GROUP BY request_type`)
		if len(calls) != 1 || calls[0]["request_type"] != "chat_intent" || num(calls[0], "n") != 1 {
			t.Fatal("direct response required another routing, retrieval or answer call", calls)
		}
		live := q.one(`SELECT steps FROM chat_request_live WHERE request_id=$1`, turn["id"])
		for _, step := range workflowRecords(live["steps"]) {
			if step["stage"] == "archive" || step["stage"] == "knowledge" || step["stage"] == "selection" {
				t.Fatal("direct reply entered archive retrieval")
			}
		}
	})
	t.Logf("Sectioned direct reply completed in %s with one model call", time.Since(start))
}

func TestLiveChatSectionedArchiveIntentKeepsControlPrivate(t *testing.T) {
	s := livePreviewServer(t)
	current := chatContextFixture(t, s, "", "Какие решения приняли на последней встрече учебного проекта ОРИОН? Найди в моей переписке.", false)
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		result := q.chatManageWorkflow(current, func(update chatUpdate) {
			if strings.Contains(update.Answer, "---------------") || strings.Contains(update.Answer, `"category"`) {
				t.Error("internal framing or routing JSON was exposed as public text")
			}
		})
		if result != nil {
			t.Fatal("a source-dependent question bypassed archive retrieval", result)
		}
	})
}

func TestLiveChatGeneralCapabilitiesUsesFirstPublicResponse(t *testing.T) {
	s := liveConnectionServer(t)
	current := chatContextFixture(t, s, "", "Расскажи, что ты умеешь.", false)
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"id": newID(), "object_type": "chat", "object_id": current["id"], "mode": "live"}
		answer := q.chatManageWorkflow(current, func(chatUpdate) {})
		if answer == nil || str(answer, "answer") == "" || boolean(answer, "tool_agent") {
			t.Fatal("general application overview entered unnecessary discovery")
		}
		rows := q.rows("SELECT request_type FROM llm_recent_requests")
		if len(rows) != 1 || rows[0]["request_type"] != "chat_intent" {
			t.Fatal("overview required extra model calls", rows)
		}
	})
}

func TestLiveChatToolStartSchemaGeneratesValidatedAnswer(t *testing.T) {
	s := liveConnectionServer(t)
	policyJob(t, s, func(q *request) {
		answer, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Reasoning: true, Prompt: `Верни JSON по схеме. Запрос учебный: ответь «Готово». action=answer, понимание и критерий — ответить этим словом; scope и plan пустые, current_step — «Отвечаю», completion.status=achieved, completion.basis — «Ответ подготовлен».`, Input: M{"user_request": "Ответь: Готово.", "tools": []M{{"id": "core.application.capabilities"}}}})
		if err != nil {
			t.Fatal(err)
		}
		if answer["action"] != "answer" || str(answer, "answer") == "" {
			t.Fatal("tool planner did not generate a validated answer")
		}
	})
}
