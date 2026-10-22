package server

import (
	"context"
	"testing"
)

func TestReviewSemanticFieldsAutosaveAndProtectedParameters(t *testing.T) {
	s := testServer(t)
	definitionID := workflowExplicitTaskConfirmation(t, s)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_review_mail", "label": "Synthetic review mail", "source_type": "exchange", "enabled": false}, 201)
	var task, review, event M
	ragJob(t, s, func(q *request) {
		event = q.createEvent(M{"source_id": "synthetic_review_mail", "source_type": "exchange", "external_id": "synthetic-review-letter", "event_type": "email", "subject": "Synthetic review context", "body": "Synthetic evidence", "occurred_at": "2026-01-01T09:00:00Z", "content_hash": "synthetic-review-letter"})
		task = q.createTask(M{"title": "Проверить вымышленный каталог", "description": "Сверить записи.", "status": "NEEDS_CONFIRMATION", "priority": "NORMAL", "manually_created": false, "confidence": 0.6, "source_event_id": event["id"]})
	})
	var runID string
	ragJob(t, s, func(q *request) {
		runID = str(q.wfOne(`SELECT id FROM wf_runs WHERE object_type='task' AND object_id=$1 AND definition_id=$2`, task["id"], definitionID), "id")
	})
	s.drainWorkflow(context.Background(), runID)
	ragJob(t, s, func(q *request) { review = q.wfOne(`SELECT * FROM wf_reviews WHERE run_id=$1`, runID) })
	id := str(review, "id")
	item := call(t, s, "GET", "/api/v1/review/"+id, nil, 200).(map[string]any)
	if item["title"] != task["title"] {
		t.Fatal("generic confirmation title hides actual task")
	}
	if obj(item, "source")["id"] != event["id"] || obj(item, "source")["kind"] != "event" {
		t.Fatal("review lost the original message link")
	}
	fields := workflowRecords(item["fields"])
	if len(fields) == 0 {
		t.Fatal("missing semantic fields")
	}
	for _, field := range fields {
		for _, part := range stringsArray(field["path"]) {
			if setOf([]string{"id", "status", "confidence", "created_at", "source_event_id", "analysis_model"})[part] {
				t.Fatal("system parameter exposed as approval content")
			}
		}
	}
	revision := item["revision"]
	call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": revision, "path": []string{"task", "id"}, "value": newID()}, 422)
	call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": revision, "path": []string{"task", "status"}, "value": "COMPLETED"}, 422)
	edited := call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": revision, "path": []string{"task", "title"}, "value": "Сверить вымышленную спецификацию"}, 200).(map[string]any)
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"revision": revision, "status": "APPROVED"}, 409)
	call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": revision, "path": []string{"task", "description"}, "value": "Устаревшая правка"}, 409)
	payload := obj(edited, "payload")
	if obj(payload, "task")["id"] != task["id"] || obj(payload, "task")["confidence"] != task["confidence"] {
		t.Fatal("field edit changed system parameters")
	}
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"revision": edited["revision"], "status": "APPROVED"}, 200)
	s.drainWorkflow(context.Background(), runID)
	ragJob(t, s, func(q *request) {
		row := q.get("tasks", task["id"])
		if row["title"] != "Сверить вымышленную спецификацию" || row["status"] != "NEW" {
			t.Fatal("approved semantic edits did not reach task")
		}
	})
	call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": edited["revision"], "path": []string{"task", "title"}, "value": "Поздняя правка"}, 409)
}

func TestReviewMailFieldEditKeepsOtherPayloadAndDecisionRevision(t *testing.T) {
	s := testServer(t)
	item := call(t, s, "POST", "/api/v1/review", M{"category": "mail", "title": "Вымышленное письмо", "payload": M{"subject": "Вымышленная тема", "body": "Первый текст", "recipients": []string{"recipient@example.test"}, "source_id": "private-source-reference"}}, 201).(map[string]any)
	id := str(item, "id")
	edited := call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": item["revision"], "path": []string{"body"}, "value": "Отредактированный текст"}, 200).(map[string]any)
	if str(obj(edited, "payload"), "source_id") != "private-source-reference" {
		t.Fatal("autosave lost mail system context")
	}
	call(t, s, "PUT", "/api/v1/review/"+id+"/field", M{"revision": edited["revision"], "path": []string{"recipients"}, "value": []string{"invalid"}}, 422)
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"revision": item["revision"], "status": "APPROVED"}, 409)
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"revision": edited["revision"], "status": "REJECTED"}, 200)
}

func TestReviewStructuredSemanticContent(t *testing.T) {
	payload := M{"analysis": M{"decisions": []any{M{"text": "Вымышленное решение", "confidence": 0.7, "id": "private-id"}}}, "model": M{"name": "hidden-model", "description": "hidden-settings"}}
	fields := reviewContentFields(payload, true)
	if len(fields) != 1 || hash(fields[0]["path"]) != hash([]string{"analysis", "decisions", "0", "text"}) {
		t.Fatal("structured semantic content was not separated from system state", fields)
	}
	changed := reviewFieldValue(payload, []string{"analysis", "decisions", "0", "text"}, "Уточнённое решение")
	if hash(payload) == hash(changed) {
		t.Fatal("structured edit was not applied")
	}
}
