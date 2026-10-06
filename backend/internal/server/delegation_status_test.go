package server

import "testing"

func TestStatusOnlyOutgoingMail(t *testing.T) {
	for _, test := range []struct {
		body   string
		status bool
	}{
		{"На данный момент задачи следующие:\n* Собрать перечень методов\n* Реализовать логирование", true},
		{"FYI\n\nС уважением,\nМаксим\nОт: Иван\nПрошу подготовить отчёт", true},
		{"На данный момент задачи следующие:\nИван, пожалуйста, собери перечень методов", false},
		{"Иван, подготовь отчёт о поставках", false},
	} {
		if got := statusOnlyOutgoingMail(test.body); got != test.status {
			t.Errorf("statusOnlyOutgoingMail(%q) = %v, want %v", test.body, got, test.status)
		}
	}
}

func TestOutgoingDelegationEvidence(t *testing.T) {
	for _, tc := range []struct {
		body, evidence string
		allowed        bool
	}{
		{"Ссылка на материал: https://tracker.example.test/DEMO-1. Ровно под требования, которые прислал Павел.", "Ровно под требования, которые прислал Павел.", false},
		{"Павел, подготовь сводку по материалам.", "Павел, подготовь сводку по материалам.", true},
		{"Материал отправил.\nFrom: planner@example.test\nПавел, подготовь сводку по материалам.", "Павел, подготовь сводку по материалам.", false},
	} {
		if got := outgoingDelegationEvidence(M{}, tc.body, tc.evidence); got != tc.allowed {
			t.Errorf("outgoingDelegationEvidence(%q, %q) = %v, want %v", tc.body, tc.evidence, got, tc.allowed)
		}
	}
}

func TestStatusMailDoesNotCreateDelegation(t *testing.T) {
	s := testServer(t)
	body := "На данный момент задачи следующие:\n* Собрать перечень методов\n* Реализовать логирование"
	event := M{"event_type": "email", "direction": "OUTGOING", "body": body,
		"source_id": "mail", "occurred_at": "2026-09-24T10:00:00Z"}
	policyJob(t, s, func(q *request) {
		candidate := M{"delegation_id": "", "is_new": true, "title": "Собрать перечень методов",
			"assignee_name": "Иван", "assignee_email": "ivan@example.test", "evidence": "Собрать перечень методов",
			"confidence": 0.99, "status": "ASSIGNED"}
		q.applyDelegationAnalysis(event, M{"items": []any{map[string]any(candidate)}}, nil, body)
	})
	if got := policyCount(t, s, "delegations"); got != 0 {
		t.Fatalf("status email created %d delegations", got)
	}
}
