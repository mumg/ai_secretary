package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"
)

func TestTerminologyCorrectionDoesNotLearnFromTranscript(t *testing.T) {
	s := testServer(t)
	var eventID string
	original := "10:01:00 · Участник А\nОбновить ипи и сап посм."
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "fictional_mts", "label": "Fictional meeting source",
			"source_type": "plugin", "settings": M{}})
		event := q.createEvent(M{"source_id": "fictional_mts", "source_type": "plugin",
			"external_id": "transcript:fictional", "event_type": "meeting_transcript", "direction": "INCOMING",
			"thread_external_id": "fictional-thread", "subject": "Тестовая встреча", "author": "",
			"participants": []any{}, "occurred_at": time.Now().UTC(), "body": original,
			"raw_headers": M{}, "content_hash": fmt.Sprintf("%x", sha256.Sum256([]byte(original)))})
		eventID = str(event, "id")
	})
	preview := call(t, s, "POST", "/api/v1/terminology/transcripts/"+eventID+"/correct", nil, 200).(map[string]any)
	if preview["corrected_body"] != original || len(preview["replacements"].([]any)) != 0 {
		t.Fatal("unconfirmed vocabulary changed transcript", preview)
	}
	if terms := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any); len(terms) != 0 {
		t.Fatal("transcript added terminology", terms)
	}
	term := call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "EP"}, 201).(map[string]any)
	id := term["id"].(string)
	call(t, s, "POST", "/api/v1/terminology/terms/"+id+"/variants",
		M{"value": "ипи", "kind": "asr_error", "policy": "AUTO"}, 200)
	preview = call(t, s, "POST", "/api/v1/terminology/transcripts/"+eventID+"/correct", nil, 200).(map[string]any)
	if preview["corrected_body"] != "10:01:00 · Участник А\nОбновить EP и сап посм." || len(preview["replacements"].([]any)) != 1 {
		t.Fatal("confirmed variant was not applied", preview)
	}
	var stored string
	if err := s.Pool.QueryRow(context.Background(), "SELECT body FROM communication_events WHERE id=$1", eventID).Scan(&stored); err != nil || stored != original {
		t.Fatalf("original transcript changed: %q, %v", stored, err)
	}
	call(t, s, "POST", "/api/v1/terminology/transcripts/"+eventID+"/feedback",
		M{"correction_id": preview["id"], "replacement_index": 0, "accepted": false}, 200)
	reviewed := call(t, s, "GET", "/api/v1/terminology/transcripts/"+eventID, nil, 200).(map[string]any)
	if reviewed["effective_body"] != original {
		t.Fatal("rejected correction remained effective", reviewed)
	}
	if terms := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any); len(terms) != 1 {
		t.Fatal("feedback changed dictionary", terms)
	}
	call(t, s, "POST", "/api/v1/terminology/transcripts/"+eventID+"/reanalyze", nil, 200)
	var state string
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", eventID).Scan(&state); err != nil || state != "PENDING" {
		t.Fatalf("transcript was not queued for reanalysis: %q, %v", state, err)
	}
}

func TestTerminologyDoesNotScanDocuments(t *testing.T) {
	s := testServer(t)
	var fileID, resultID string
	ragJob(t, s, func(q *request) {
		file := q.ragReturning(`WITH changed AS (INSERT INTO rag_documents(kind,origin_id,title,content,version)
			VALUES('file','fictional-guide','Guide to SAP POSDM','SAP POSDM describes a fictional component.','v1') RETURNING *)
			SELECT * FROM changed`)
		fileID = str(file, "id")
		result := q.ragReturning(`WITH changed AS (INSERT INTO rag_documents(kind,origin_id,title,content,version)
			VALUES('result','fictional-summary','Meeting result','EP was discussed.','v1') RETURNING *)
			SELECT * FROM changed`)
		resultID = str(result, "id")
	})
	call(t, s, "POST", "/api/v1/terminology/sources", M{"document_id": resultID}, 410)
	call(t, s, "POST", "/api/v1/terminology/sources", M{"document_id": fileID}, 410)
	if s.processTerminologyDocuments(context.Background()) {
		t.Fatal("automatic scanner still active")
	}
	items := call(t, s, "GET", "/api/v1/terminology/terms", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 0 {
		t.Fatal("documents populated dictionary")
	}
}

func TestTranscriptPostprocessFeedbackSurvivesDictionaryRevision(t *testing.T) {
	s := testServer(t)
	original := "10:01:00 · Участник А\nипи и Cloде."
	eventID := ""
	ragJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_asr", "label": "Synthetic ASR", "source_type": "plugin", "settings": M{}})
		event := q.createEvent(M{"source_id": "synthetic_asr", "source_type": "plugin", "external_id": "synthetic-transcript",
			"event_type": "meeting_transcript", "body": original, "participants": []any{}, "occurred_at": time.Now().UTC(),
			"content_hash": fmt.Sprintf("%x", sha256.Sum256([]byte(original)))})
		eventID = str(event, "id")
	})
	path := "/api/v1/terminology/transcripts/" + eventID
	first := call(t, s, "POST", path+"/correct", nil, 200).(map[string]any)
	if first["effective_body"] != "10:01:00 · Участник А\nипи и Claude." || len(array(first["replacements"])) != 1 {
		t.Fatal("bundled rules not connected to the actual correction path", first)
	}
	call(t, s, "POST", path+"/feedback", M{"correction_id": first["id"], "replacement_index": 0, "accepted": false}, 200)
	term := call(t, s, "POST", "/api/v1/terminology/terms", M{"canonical": "EP"}, 201).(map[string]any)
	call(t, s, "POST", "/api/v1/terminology/terms/"+str(term, "id")+"/variants", M{"value": "ипи", "kind": "asr_error", "policy": "AUTO"}, 200)
	second := call(t, s, "POST", path+"/correct", nil, 200).(map[string]any)
	if second["id"] == first["id"] || second["effective_body"] != "10:01:00 · Участник А\nEP и Cloде." {
		t.Fatal("new dictionary revision reapplied a rejected edit", second)
	}
	read := call(t, s, "GET", path, nil, 200).(map[string]any)
	feedback := workflowRecords(read["feedback"])
	if len(feedback) != 1 || num(feedback[0], "replacement_index") != 1 || boolean(feedback[0], "accepted") {
		t.Fatal("inherited rejection did not follow the edit's new index", read)
	}
	replay := call(t, s, "POST", path+"/correct", nil, 200).(map[string]any)
	if replay["id"] != second["id"] || replay["effective_body"] != second["effective_body"] {
		t.Fatal("correction replay is not stable", replay)
	}
	var stored string
	if err := s.Pool.QueryRow(context.Background(), "SELECT body FROM communication_events WHERE id=$1", eventID).Scan(&stored); err != nil || stored != original {
		t.Fatal("postprocessing changed the original transcript", stored, err)
	}
}
