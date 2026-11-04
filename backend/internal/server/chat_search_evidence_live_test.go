//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatAbbreviationAndEmptySearchStayGrounded(t *testing.T) {
	s := livePreviewServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	queueToolSource(t, s, "synthetic-committee")
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state)
VALUES(gen_random_uuid(),'synthetic-committee','imap','synthetic-committee-live','email','INCOMING','Архитектурный комитет учебного стенда','Решили использовать модуль ORBIT-581. Это принятое решение, а не предложение.','[]','{}',now(),'synthetic-committee-live','DONE')`)
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	rows := []M{}
	row := livePreviewTurn(t, s, str(session, "id"), "Что решили на последнем арх комитете?")
	rows = append(rows, pick(row, "query", "answer", "references", "status"))
	if !strings.Contains(str(row, "answer"), "ORBIT-581") {
		row = livePreviewTurn(t, s, str(session, "id"), "Под арх комитетом я понимаю архитектурный комитет учебного стенда. Найди его принятое решение в архиве.")
		rows = append(rows, pick(row, "query", "answer", "references", "status"))
	}
	if !strings.Contains(str(row, "answer"), "ORBIT-581") || len(workflowRecords(row["references"])) == 0 {
		t.Error("architectural committee decision was not retrieved and cited")
	}
	emptySession := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	empty := livePreviewTurn(t, s, str(emptySession, "id"), "Что решил комитет проекта QUARTZ-000? Интересует только этот вымышленный проект; не подменяй его другим.")
	rows = append(rows, pick(empty, "query", "answer", "references", "status"))
	for _, result := range rows {
		for _, field := range []string{"conversation_memory", "working_context", "object_context", "null", "[]"} {
			if strings.Contains(str(result, "answer"), field) {
				t.Errorf("service field %q leaked into an ordinary search answer", field)
			}
		}
	}
	if strings.Contains(str(empty, "answer"), "ORBIT-581") || len(workflowRecords(empty["references"])) != 0 {
		t.Error("empty search was replaced with an unrelated committee's decision")
	}
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	presentationWrite(filepath.Join(root, "abbreviation-and-empty-search.json"), rows)
}

func TestLiveChatLatestMeetingUsesPrimaryChronology(t *testing.T) {
	s := livePreviewServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	chatChronologyArchive(t, s)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := livePreviewTurn(t, s, str(session, "id"), "Что решили на последнем учебном архитектурном совете?")
	latestCited := false
	for _, reference := range workflowRecords(row["references"]) {
		latestCited = latestCited || strings.HasPrefix(str(reference, "occurred_at"), "2026-01-25")
	}
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	presentationWrite(filepath.Join(root, "latest-meeting-chronology.json"), pick(row, "query", "answer", "references", "status"))
	if !strings.Contains(str(row, "answer"), "NEW-307") || !latestCited {
		t.Fatal("last meeting was replaced by the old decision or by the newer forwarding date")
	}
	for _, field := range []string{"semantic_summary", "primary_sources", "(body)", "body_truncated"} {
		if strings.Contains(str(row, "answer"), field) {
			t.Errorf("technical field %q leaked into the ordinary meeting answer", field)
		}
	}
}
