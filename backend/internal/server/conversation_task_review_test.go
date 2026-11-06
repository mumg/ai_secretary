package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Existing transport tests use explicit request fixtures. Keep the independent
// review exchange out of their summary-call counters, without hiding it.
func answerSyntheticTaskReview(w http.ResponseWriter, payload M) bool {
	if obj(obj(payload, "format"), "properties")["verdicts"] == nil {
		return false
	}
	var input M
	check(json.Unmarshal([]byte(str(workflowRecords(payload["messages"])[1], "content")), &input))
	verdicts := []M{}
	for _, item := range workflowRecords(input["proposed_tasks"]) {
		quote := workflowRecords(item["evidence"])[0]
		verdicts = append(verdicts, M{"candidate_id": item["candidate_id"], "kind": "request", "assignee": "user", "evidence_message_id": quote["message_id"], "evidence_quote": quote["quote"], "reason": "Подтверждённая тестовая просьба"})
	}
	writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"verdicts": verdicts}))}})
	return true
}

func TestConversationTaskProofRejectsReactionsForeignPromisesAndInventedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, kind, owner, direction, message, quote string
		allowed                                      bool
	}{
		{"reaction", "not_action", "user", "INCOMING", "m1", "Обсудили сервис.", false},
		{"uncertain action", "uncertain", "user", "INCOMING", "m1", "Обсудили сервис.", false},
		{"foreign promise", "commitment", "user", "INCOMING", "m1", "Обсудили сервис.", false},
		{"other owner", "request", "other", "INCOMING", "m1", "Обсудили сервис.", false},
		{"invented source", "request", "user", "INCOMING", "unknown", "Обсудили сервис.", false},
		{"invented quote", "request", "user", "INCOMING", "m1", "Сделай отчёт.", false},
		{"empty quote", "request", "user", "INCOMING", "m1", "", false},
		{"verified request", "request", "user", "INCOMING", "m1", "Обсудили сервис.", true},
		{"uncertain owner of real request", "request", "uncertain", "INCOMING", "m1", "Обсудили сервис.", true},
		{"own commitment", "commitment", "user", "OUTGOING", "m1", "Обсудили сервис.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := conversationSource{Event: M{"external_id": "m1", "body": "Обсудили сервис.", "direction": tc.direction}}
			_, allowed := conversationTaskProof(M{"kind": tc.kind, "assignee": tc.owner, "evidence_message_id": tc.message, "evidence_quote": tc.quote}, []conversationSource{source})
			if allowed != tc.allowed {
				t.Fatalf("allowed=%v, want %v", allowed, tc.allowed)
			}
		})
	}
}

func TestConversationTaskReviewRejectsReactionButKeepsPoliteRequest(t *testing.T) {
	for _, tc := range []struct {
		name, body, verdict string
		confidence          float64
		want                int
	}{
		{"reaction at high confidence", "Ну и как они предлагают работать с этим учебным сервисом 🙈", "not_action", .99, 0},
		{"reaction at low confidence", "Ну и как они предлагают работать с этим учебным сервисом 🙈", "not_action", .30, 0},
		{"polite request at low confidence", "Сможешь сравнить учебные варианты к пятнице?", "request", .30, 1},
		{"missing verdict", "Сможешь сравнить учебные варианты к пятнице?", "missing", .99, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic-intent", "label": "Учебный чат", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test", "initial_assignment_days": 30}}, 201)
			var event M
			policyJob(t, s, func(q *request) {
				event = q.createEvent(M{"source_id": "synthetic-intent", "source_type": "plugin", "event_type": "message", "external_id": "m1", "thread_external_id": "synthetic-thread", "direction": "INCOMING", "author": "colleague@example.test", "participants": []M{{"address": "owner@example.test", "role": "to"}}, "body": tc.body, "subject": "Учебное обсуждение", "occurred_at": time.Now().Add(-time.Minute), "content_hash": hash(tc.body)})
				q.rebuildThread(event, M{})
			})
			reviewCalls := 0
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				if obj(obj(payload, "format"), "properties")["verdicts"] != nil {
					reviewCalls++
					if tc.verdict == "missing" {
						writeJSON(w, 200, M{"message": M{"content": `{"verdicts":[]}`}})
						return
					}
					var input M
					check(json.Unmarshal([]byte(str(workflowRecords(payload["messages"])[1], "content")), &input))
					proposed := workflowRecords(input["proposed_tasks"])
					if len(proposed) != 1 || proposed[0]["confidence"] != nil {
						t.Error("invalid review candidates", proposed)
					}
					writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"verdicts": []M{{"candidate_id": "C1", "kind": tc.verdict, "assignee": "user", "evidence_message_id": "m1", "evidence_quote": tc.body, "reason": "Тестовое решение по смыслу сообщения"}}}))}})
					return
				}
				candidate := M{"title": "Сравнить учебные варианты", "assignee": "user", "assignee_address": "owner@example.test", "confidence": tc.confidence, "priority": "NORMAL"}
				writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": "Учебное обсуждение вариантов.", "tasks": []M{{"message_ids": []string{"m1"}, "evidence": []M{{"message_id": "m1", "quote": tc.body}}, "task": candidate}}}))}})
			}))
			defer up.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-intent-review", "auto_create_confidence": .85}}}, 200)
			if !s.processThreadTopics(t.Context()) {
				t.Fatal("chat not processed")
			}
			if reviewCalls != 1 {
				t.Fatal("independent review not called once", reviewCalls)
			}
			policyJob(t, s, func(q *request) {
				tasks := q.rows("SELECT * FROM tasks WHERE source_event_id=$1", event["id"])
				if len(tasks) != tc.want {
					t.Fatal("wrong task count", len(tasks), tc.want)
				}
				stored := q.get("communication_events", event["id"])
				if tc.verdict == "missing" {
					if stored["analysis_state"] == "COMPLETED" {
						t.Fatal("incomplete review marked message complete")
					}
					return
				}
				reviews := workflowRecords(obj(stored, "analysis_result")["task_assignment_reviews"])
				if stored["analysis_state"] != "COMPLETED" || len(reviews) != 1 || reviews[0]["kind"] != tc.verdict {
					t.Fatal("review was not recorded", stored["analysis_state"], reviews)
				}
				if tc.want == 1 {
					if tasks[0]["status"] != "NEEDS_CONFIRMATION" || reviews[0]["task_id"] != tasks[0]["id"] {
						t.Fatal("real low-confidence request lost confirmation semantics")
					}
					explanation := q.assignmentExplanation("task", str(tasks[0], "id"))
					if len(workflowRecords(explanation["recorded_task_reviews"])) != 1 {
						t.Fatal("explanation lost recorded review")
					}
				} else if reviews[0]["outcome"] != "rejected_intent_or_proof" {
					t.Fatal("rejection not recorded")
				}
			})
		})
	}
}
