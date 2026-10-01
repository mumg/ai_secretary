//go:build regression

package server

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestReportedDelegationTransferRegression(t *testing.T) {
	var tc struct {
		ID               string                       `json:"id"`
		ReportedBehavior string                       `json:"reported_behavior"`
		ExpectedBehavior string                       `json:"expected_behavior"`
		Assignment       string                       `json:"assignment"`
		Assignee         struct{ Name, Email string } `json:"assignee"`
		Transfer         string                       `json:"transfer"`
		NewAssignee      struct{ Name, Email string } `json:"new_assignee"`
		Mention          string                       `json:"mention"`
	}
	content, err := os.ReadFile("../../../regression/delegation-cases/delegation-transfer.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(content, &tc); err != nil {
		t.Fatal(err)
	}
	if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Assignment == "" || tc.Transfer == "" || tc.Mention == "" || tc.Assignee.Email == "" || tc.NewAssignee.Email == "" {
		t.Fatal("incomplete delegation regression case")
	}
	s := testServer(t)
	base := time.Now().UTC().Add(-3 * time.Hour)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false, "settings": M{"username": "owner@example.test", "initial_assignment_days": 30}}, 201)
	assignment := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": "regression-assignment", "event_type": "email", "direction": "OUTGOING", "thread_external_id": tc.ID, "author": "owner@example.test", "body": tc.Assignment, "occurred_at": base.Format(time.RFC3339)}, 202).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.applyDelegationAnalysis(assignment, M{"items": []any{map[string]any(M{"delegation_id": "", "is_new": true, "title": "Подготовить отчёт", "assignee_name": tc.Assignee.Name, "assignee_email": tc.Assignee.Email, "evidence": tc.Assignment, "confidence": .99, "status": "ASSIGNED"})}}, nil, tc.Assignment)
	})
	items := call(t, s, "GET", "/api/v1/delegations", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatal("initial delegation missing", items)
	}
	id := str(items[0].(map[string]any), "id")
	for index, body := range []string{tc.Mention, tc.Transfer} {
		event := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + body, "event_type": "email", "direction": "INCOMING", "thread_external_id": tc.ID, "author": tc.Assignee.Email, "participants": []M{{"name": tc.NewAssignee.Name, "address": tc.NewAssignee.Email}}, "body": body, "occurred_at": base.Add(time.Duration(index+1) * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
		policyJob(t, s, func(q *request) {
			q.applyDelegationAnalysis(event, M{"items": []any{map[string]any(M{"delegation_id": id, "is_new": false, "reassigned": index == 1, "assignee_name": tc.NewAssignee.Name, "assignee_email": tc.NewAssignee.Email, "evidence": body, "confidence": .99, "status": "ASSIGNED"})}}, q.rows("SELECT * FROM delegations"), body)
		})
		want := tc.Assignee.Email
		if index == 1 {
			want = tc.NewAssignee.Email
		}
		if got := call(t, s, "GET", "/api/v1/delegations/"+id, nil, 200).(map[string]any)["assignee_email"]; got != want {
			t.Fatalf("after message %d: assignee = %v, want %s", index, got, want)
		}
	}
}
