//go:build live_llm

package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const memoryCoverageQuery = "Подготовь для руководителя полный список технологий и их версий по продукту DEMO_PRODUCT. Покажи отдельно стек каждого сервиса. Если версия не указана, так и отметь."

func TestLiveChatMemoryCoverageRepair(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	entry := memoryCardCoverageFixture(t, s)
	for attempt := 1; attempt <= 3; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			turn := chatContextFixture(t, s, "", memoryCoverageQuery, false)
			searchRun := previewRun(t, s, turn, "core.memory.search", M{"within": "DEMO_PRODUCT", "aspect": "tech_stack"})
			plan := syntheticChatExecutionState()
			plan["cursor"] = 1
			plan["completed"] = []M{{"step_id": "synthetic_batch", "result": "Найдены записи продукта, но не все тексты карточек"}}
			const issue = "Конец списка записей не подтверждает полноту текстов карточек: у DEMO_B.stack truncated=true. Дочитай её через read до конца, затем сведи технологии обоих компонентов."
			agent := M{"turn": 0, "understanding": M{"goal": turn["query"], "completion_criteria": []string{"Все технологии и версии сервисов продукта подтверждены источниками", "Технологии отнесены к своим сервисам"}, "scope": []string{"Учебный продукт DEMO_PRODUCT, только чтение"}}, "execution_plan": plan, "completion_feedback": M{"valid": false, "issues": []string{issue}}}
			agent["understanding_updates"] = hash(turn["user_updates"])
			var runID string
			artifactTestJob(t, s, func(q *request) {
				search := obj(obj(q.wfOne("SELECT output FROM wf_runs WHERE id=$1", searchRun), "output"), "context")
				agent["observations"] = []M{{"run_id": searchRun, "tool_id": "core.memory.search", "status": "COMPLETED", "arguments": M{"within": "DEMO_PRODUCT", "aspect": "tech_stack"}, "result": search["tool_result"]}, {"status": "invalid_completion", "error": issue, "issues": []string{issue}}}
				q.workflowSeed()
				graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
				graph.Nodes[0].Parameters = M{"object_type": "chat"}
				env := M{"date": time.Now().Format(time.RFC3339), "sender": nil, "participants": []any{}, "title": "Synthetic coverage continuation", "original": turn, "context": M{"tool_agent": agent}, "source": M{"kind": "synthetic"}}
				run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
				runID = str(run, "id")
			})
			for deadline := time.Now().Add(7 * time.Minute); time.Now().Before(deadline); {
				policySQL(t, s, "UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')")
				s.processWorkflowStep(t.Context(), "")
				var done bool
				artifactTestJob(t, s, func(q *request) {
					done = q.wfOne("SELECT state FROM wf_runs WHERE id=$1", runID)["state"] == "COMPLETED" || q.get("chat_requests", str(turn, "id"))["control_state"] == "PAUSED"
				})
				if done {
					break
				}
			}
			artifactTestJob(t, s, func(q *request) {
				row := q.get("chat_requests", str(turn, "id"))
				run := q.wfOne("SELECT state,output FROM wf_runs WHERE id=$1", runID)
				saved := obj(obj(obj(run, "output"), "context"), "tool_agent")
				journeyArtifact(t, "memory-coverage-repair-"+fmt.Sprint(attempt), M{"request": row, "agent": saved, "activity": q.rows("SELECT kind,title,details FROM chat_activity WHERE request_id=$1 ORDER BY id", turn["id"])})
				if run["state"] != "COMPLETED" || row["control_state"] == "PAUSED" {
					t.Fatal("coverage repair did not finish", run["state"], row["control_state"])
				}
				for _, fact := range []string{"DEMO_A", "DEMO_B", "DemoRuntime", "3.2", "DemoStore", "16.4"} {
					if !strings.Contains(str(row, "answer"), fact) {
						t.Error("answer lost source fact", fact)
					}
				}
				read := false
				for _, p := range workflowRecords(saved["context_preparation"]) {
					if p["tool_id"] == "core.memory.read" && obj(p, "arguments")["card_key"] == obj(entry, "card")["key"] {
						read = true
					}
				}
				for _, p := range workflowRecords(saved["observations"]) {
					if p["tool_id"] == "core.memory.read" && obj(p, "arguments")["card_key"] == obj(entry, "card")["key"] {
						read = true
					}
				}
				if !read {
					t.Fatal("real LLM did not read the omitted card")
				}
				if q.one("SELECT content FROM memory_entries WHERE id=$1", entry["id"])["content"] != entry["content"] {
					t.Fatal("read-only repair changed memory")
				}
			})
		})
	}
}

func TestLiveChatMemoryCoverageFromRequest(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	entry := memoryBusinessCoverageFixture(t, s)
	row := journeyTurnWithin(t, s, journeySession(t, s), memoryCoverageQuery, 10*time.Minute)
	journeyFacts(t, row, stringsArray(entry["expected"])...)
	lower := strings.ToLower(str(row, "answer"))
	unknown := false
	for _, word := range []string{"не указан", "неизвест", "нет данных", "н/д", "не определ", "отсутств"} {
		unknown = unknown || strings.Contains(lower, word)
	}
	if !unknown {
		t.Error("unknown queue version was not marked")
	}
	for _, technical := range []string{"next_offset", "text_complete", "truncated=", "core.memory.", "ref_"} {
		if strings.Contains(str(row, "answer"), technical) {
			t.Error("business answer exposed internal protocol", technical)
		}
	}
}
