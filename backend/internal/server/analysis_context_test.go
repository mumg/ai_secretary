package server

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestMessageAndFocusedAnalysisShareContext(t *testing.T) {
	s := testServer(t)
	probe := mailMemoryModel(t, s)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "shared_context", "label": "Synthetic shared context", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test"}}, 201)
	memoryFixture(t, s, "Synthetic prior decision", "SYNTHETIC_ACCEPTED_DECISION", "ACTIVE", nil, nil)
	add := func(id, body string, at time.Time) M {
		return M(call(t, s, "POST", "/api/v1/events", M{"source_id": "shared_context", "source_type": "imap", "external_id": id, "thread_external_id": "shared-thread", "event_type": "email", "direction": "INCOMING", "subject": "Synthetic shared conversation", "author": "sender@example.test", "participants": []M{{"role": "to", "address": "owner@example.test"}}, "body": body, "occurred_at": at.Format(time.RFC3339Nano)}, 202).(map[string]any))
	}
	previous := add("previous", "Предыдущее вымышленное сообщение.", time.Now().UTC().Add(-time.Hour))
	ragJob(t, s, func(q *request) {
		q.reconcileThread(q.get("communication_events", previous["id"]))
		q.update("communication_events", previous["id"], M{"analysis_state": "COMPLETED", "semantic_version": currentSemanticVersion, "mailing_version": currentMailingVersion, "semantic_summary": strings.Repeat("а", 3000) + "TAIL_CONTEXT_FACT", "analysis_result": M{"task_extraction_version": currentTaskExtractionVersion, "delegation_extraction_version": currentDelegationExtractionVersion}})
		q.createTask(M{"title": "Synthetic active task", "status": "NEW", "priority": "NORMAL", "source_event_id": previous["id"], "manually_created": true})
	})
	current := add("current", "Направлено вымышленное уточнение. Нового назначения нет.", time.Now().UTC())
	if !s.processEvent(context.Background()) {
		t.Fatal("initial analysis did not run")
	}
	ragJob(t, s, func(q *request) {
		event := q.get("communication_events", current["id"])
		analysis := obj(event, "analysis_result")
		analysis["task_extraction"] = M{"status": "PENDING", "attempts": 0}
		q.update("communication_events", event["id"], M{"analysis_result": analysis})
	})
	if !s.processTaskExtraction(context.Background()) {
		t.Fatal("focused analysis did not run")
	}
	var initial, focused M
	for _, c := range probe.snapshot() {
		if c.stage == "message_analysis" {
			initial = c.input
		}
		if c.stage == "task_extraction" {
			focused = c.input
		}
	}
	if initial == nil || focused == nil {
		t.Fatal("both analysis paths must reach the model")
	}
	for _, field := range []string{"body", "user_identity", "assignment_signals", "previous_thread_summary", "previous_events_in_thread", "active_tasks_in_thread", "attachments_text", "accepted_memory", "external_resources", "external_resource_gaps"} {
		if !reflect.DeepEqual(initial[field], focused[field]) {
			t.Fatalf("shared context drifted for %s", field)
		}
	}
	if !strings.Contains(str(focused, "previous_thread_summary"), "TAIL_CONTEXT_FACT") {
		t.Fatal("focused analysis lost the prior decision after character 2000")
	}
}

func TestAnalysisCheckpointReturnsEffectiveModel(t *testing.T) {
	s := testServer(t)
	probe := mailMemoryModel(t, s)
	callSpec := AnalysisRequest{Purpose: "archive_answer", Scope: &AnalysisScope{ID: "11111111-1111-4111-8111-111111111111", Key: "metadata"}, Prompt: "Synthetic request", Input: M{"query": "Synthetic question"}}
	var first, second AnalysisResponse
	ragJob(t, s, func(q *request) { first = must(q.analyze(callSpec)) })
	ragJob(t, s, func(q *request) { second = must(q.analyze(callSpec)) })
	if first.Model.Name != "synthetic-mail-memory" || second.Model != first.Model || !reflect.DeepEqual(first.Value, second.Value) || len(probe.snapshot()) != 1 {
		t.Fatal("cached analysis lost its effective model or regenerated the answer")
	}
	var saved []byte
	if err := s.Pool.QueryRow(context.Background(), "SELECT result FROM llm_analysis_steps WHERE scope_id=$1", callSpec.Scope.ID).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	var oldReader M
	if err := json.Unmarshal(saved, &oldReader); err != nil {
		t.Fatal(err)
	}
	if str(oldReader, "answer") != str(first.Value, "answer") {
		t.Fatal("new checkpoint cannot be read by the old result-only reader")
	}
	delete(oldReader, "_analysis_model")
	if _, err := s.Pool.Exec(context.Background(), "UPDATE llm_analysis_steps SET result=$2 WHERE scope_id=$1", callSpec.Scope.ID, must(json.Marshal(oldReader))); err != nil {
		t.Fatal(err)
	}
	ragJob(t, s, func(q *request) { second = must(q.analyze(callSpec)) })
	if second.Model.Name != "" || !reflect.DeepEqual(first.Value, second.Value) || len(probe.snapshot()) != 1 {
		t.Fatal("legacy checkpoint was not reused")
	}
}
