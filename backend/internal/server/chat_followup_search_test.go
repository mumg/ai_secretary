package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatAsksRAGForMissingEvidence(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	ragJob(t, s, func(q *request) {
		q.ragPutDocument("file", "synthetic-orion-plan", "", "", "План ОРИОН", "Код ОРИОН: крайний срок — 5 мая.", M{})
	})
	if !s.processRAG(context.Background()) {
		t.Fatal("synthetic document was not indexed")
	}
	selectionCalls := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		messages := payload["messages"].([]any)
		var input M
		if err := json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		answer := ""
		if candidates, ok := input["candidates"].([]any); ok {
			selectionCalls++
			if len(candidates) == 0 {
				answer = `{"reference_ids":[],"search_queries":["ОРИОН срок"]}`
			} else {
				if len(input["searched_queries"].([]any)) != 2 {
					t.Error("follow-up query history was not supplied")
				}
				id := str(M(candidates[0].(map[string]any)), "reference_id")
				answer = string(must(json.Marshal(M{"reference_ids": []string{id}, "search_queries": []string{}})))
			}
		} else if records, ok := input["records"].([]any); ok {
			if len(records) != 1 || !strings.Contains(str(M(records[0].(map[string]any)), "body"), "5 мая") {
				t.Error("follow-up evidence was not passed to the answer model")
			}
			answer = "Крайний срок — 5 мая [E1]."
		} else {
			t.Error("unexpected model input")
		}
		writeJSON(w, 200, M{"message": M{"content": answer}, "done": true, "done_reason": "stop"})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-model", "context_length": 8192}}}, 200)
	var result M
	ragJob(t, s, func(q *request) {
		result = q.archiveAnswer(M{"query": "Когда завершится работа?", "tag_ids": []string{}}, nil)
	})
	if selectionCalls != 2 || !strings.Contains(str(result, "answer"), "5 мая") {
		t.Fatalf("follow-up search did not answer: selections=%d result=%v", selectionCalls, result)
	}
	refs := result["references"].([]M)
	if len(refs) != 1 || str(refs[0], "title") != "План ОРИОН" {
		t.Fatalf("follow-up source was not cited: %v", refs)
	}
}

func TestChatEmptySelectionPassesSearchEvidenceToConversation(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	memoryFixture(t, s, "Синтетический протокол", "Нейтральное обсуждение испытательного стенда.", "ACTIVE", nil, nil)
	var conversationCalls int
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "search"}
		}
		if _, ok := input["candidates"]; ok {
			return M{"reference_ids": []string{}, "search_queries": []string{}}
		}
		conversationCalls++
		retrieval := obj(input, "retrieval")
		if retrieval["status"] != "no_relevant_sources" || num(retrieval, "candidate_count") < 1 || num(retrieval, "selected_count") != 0 || len(stringsArray(retrieval["searched_queries"])) == 0 {
			t.Error("conversation received no evidence of the completed search; empty chat context cannot establish an empty archive")
		}
		return "По этому запросу подходящих материалов не найдено. Уточните название встречи или дату."
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := chatWorkflowTurn(t, s, session, "Какие решения приняты по синтетическому протоколу?")
	if conversationCalls != 1 || !strings.Contains(str(row, "answer"), "По этому запросу") || len(workflowRecords(row["references"])) != 0 {
		t.Fatal("empty selection did not produce a scoped, source-free response", row["status"])
	}
}

func TestChatAbbreviationFollowupSearchesArchiveAndKeepsProjectScope(t *testing.T) {
	for _, query := range []string{"Что решили на арх комитете?", "архком"} {
		t.Run(query, func(t *testing.T) {
			s := testServer(t)
			t.Setenv("RAG_EMBEDDING_URL", "")
			t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
			queueToolSource(t, s, "synthetic-committee")
			project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебный стенд"}, 201).(map[string]any))
			other := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Другой учебный проект"}, 201).(map[string]any))
			policyJob(t, s, func(q *request) {
				q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state,thread_external_id)
VALUES(gen_random_uuid(),'synthetic-committee','imap','synthetic-committee-1','email','INCOMING','Архитектурный комитет учебного стенда','Решили использовать модуль ORBIT-581.','[]','{}',now(),'synthetic-committee-1','DONE','synthetic-thread-1')`)
				q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state,thread_external_id)
VALUES(gen_random_uuid(),'synthetic-committee','imap','synthetic-committee-2','email','INCOMING','Архитектурный комитет чужого проекта','Недоступное решение OTHER-902.','[]','{}',now(),'synthetic-committee-2','DONE','synthetic-thread-2')`)
				q.exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id) VALUES('synthetic-committee','synthetic-thread-1',$1),('synthetic-committee','synthetic-thread-2',$2)`, project["id"], other["id"])
				events, _ := q.retrieveArchive(M{"query": "архитектурный комитет", "tag_ids": []string{str(project, "id")}})
				if len(events) != 1 {
					t.Fatalf("fixture must expose one architectural committee source in the selected project, got %d", len(events))
				}
			})
			selections := 0
			chatWorkflowModel(t, s, func(input M) any {
				if candidates, ok := input["candidates"]; ok {
					selections++
					if selections == 1 {
						return M{"reference_ids": []string{}, "search_queries": []string{"архивный комитет", "архитектурный комитет"}}
					}
					ids := []string{}
					for _, candidate := range workflowRecords(candidates) {
						if strings.Contains(str(candidate, "body"), "OTHER-902") {
							t.Error("follow-up archive search crossed the selected project boundary")
						}
						if strings.Contains(str(candidate, "body"), "ORBIT-581") {
							ids = append(ids, str(candidate, "reference_id"))
						}
					}
					return M{"reference_ids": ids, "search_queries": []string{}}
				}
				return "Для учебного стенда выбран ORBIT-581 [E1]."
			})
			var result M
			ragJob(t, s, func(q *request) {
				result = q.archiveAnswer(M{"query": query, "tag_ids": []string{str(project, "id")}}, nil)
			})
			if selections != 2 || !strings.Contains(str(result, "answer"), "ORBIT-581") || len(workflowRecords(result["references"])) != 1 {
				t.Fatal("expanded abbreviation did not retrieve and cite the architectural committee's source", selections, result["answer"])
			}
		})
	}
}
