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

func TestLiveChatPolicyPreservesSourceMeaning(t *testing.T) {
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
			result := q.chatToolPolicy(original, M{}, tool, M{"body": probe.body}, observations)
			presentationWrite(filepath.Join(root, probe.name+".json"), M{"result": result, "elapsed_seconds": time.Since(start).Seconds(), "evidence_projection_bytes": len(workflowJSON(q.chatPolicyObservations(observations))), "durable_observation_bytes": len(workflowJSON(observations))})
			if boolean(result, "allowed") != probe.allowed {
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
