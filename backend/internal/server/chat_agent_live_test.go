//go:build live_llm

package server

import (
	"context"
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
