package server

import (
	"strings"
	"testing"
	"time"
)

func chatChronologyArchive(t *testing.T, s *Server) {
	t.Helper()
	queueToolSource(t, s, "synthetic-chronology")
	policyJob(t, s, func(q *request) {
		for _, row := range []M{
			{"key": "older", "type": "meeting_transcript", "date": "2026-01-05T12:00:00Z", "body": "На учебном архитектурном совете выбрали прежний модуль OLD-104.", "summary": "Совет 5 января: выбран OLD-104."},
			{"key": "latest", "type": "meeting_transcript", "date": "2026-01-25T12:00:00Z", "body": strings.Repeat("Участники проверяют связь и готовность учебного стенда. ", 120) + "На учебном архитектурном совете решили перейти на модуль NEW-307.", "summary": "Совет 25 января: принято решение перейти на NEW-307 вместо OLD-104."},
			{"key": "email", "type": "email", "date": "2026-01-27T12:00:00Z", "body": "Пересылаю старое обсуждение учебного архитектурного совета от 5 января: выбрали OLD-104.", "summary": "Пересылка решения от 5 января, не новое заседание."},
		} {
			q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state,semantic_summary)
VALUES(gen_random_uuid(),'synthetic-chronology','imap',$1,$2,'INCOMING','Учебный архитектурный совет',$3,'[]','{}',$4,$1,'COMPLETED',$5)`, row["key"], row["type"], row["body"], row["date"], row["summary"])
		}
	})
}

func TestChatLatestMeetingSelectionKeepsPrimarySourceChronology(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	chatChronologyArchive(t, s)
	chatWorkflowModel(t, s, func(input M) any {
		if _, selection := input["candidates"]; selection {
			id := ""
			for _, source := range workflowRecords(input["primary_sources"]) {
				if source["event_type"] == "meeting_transcript" && strings.HasPrefix(str(source, "occurred_at"), "2026-01-25") {
					id = str(source, "reference_id")
				}
			}
			if id == "" {
				t.Error("selection cannot compare primary meeting dates independently of excerpts and newer forwarded mail")
			}
			return M{"reference_ids": []string{id}, "search_queries": []string{}}
		}
		for _, record := range workflowRecords(input["records"]) {
			if strings.Contains(str(record, "semantic_summary"), "NEW-307") {
				return "25 января выбрали NEW-307 [" + str(record, "reference_id") + "]."
			}
		}
		return "5 января выбрали OLD-104."
	})
	var result M
	ragJob(t, s, func(q *request) {
		result = q.archiveAnswer(M{"query": "Что решили на последнем учебном архитектурном совете?", "tag_ids": []string{}}, nil)
	})
	if !strings.Contains(str(result, "answer"), "NEW-307") || len(workflowRecords(result["references"])) != 1 {
		t.Fatal("last meeting was replaced with an older decision or a forwarded email", result["answer"])
	}
}

func TestNaturalMeetingQuestionDoesNotFillArchiveLimitWithQuestionWords(t *testing.T) {
	s := testServer(t)
	t.Setenv("RAG_EMBEDDING_URL", "")
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	queueToolSource(t, s, "synthetic-query-noise")
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state)
SELECT gen_random_uuid(),'synthetic-query-noise','imap',n::text,'meeting_transcript','INCOMING','Учебный эксплуатационный совет','На последнем совете решили проверить другой учебный стенд.','[]','{}','2026-02-20T12:00:00Z'::timestamptz+n*interval '1 minute',n::text,'COMPLETED' FROM generate_series(1,30) n`)
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state)
VALUES(gen_random_uuid(),'synthetic-query-noise','imap','architecture','meeting_transcript','INCOMING','Учебный архитектурный комитет','Выбран учебный модуль TARGET-207.','[]','{}','2026-02-10T12:00:00Z','architecture','COMPLETED')`)
		events, _ := q.retrieveArchive(M{"query": "что решили на последнем арх комитете ?", "tag_ids": []string{}})
		found := false
		for _, event := range events {
			found = found || strings.Contains(str(event, "body"), "TARGET-207")
		}
		if !found {
			t.Fatal("question words displaced the requested meeting behind the archive candidate limit")
		}
	})
}

func TestLiteralArchiveTopicKeepsWordsUsedAsQuestionQualifiers(t *testing.T) {
	intent := parseSearch("Решили на последнем совете", time.Now(), true)
	words := map[string]bool{}
	for _, word := range intent.terms {
		words[word] = true
	}
	if !words["решили"] || !words["последнем"] {
		t.Fatal("literal topic search lost words from the title", intent.terms)
	}
}
