package server

import (
	"reflect"
	"testing"
)

func TestTaskListOrderSurvivesViewingAndRefresh(t *testing.T) {
	s := testServer(t)
	ids := []string{"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "00000000-0000-4000-8000-000000000003"}
	var baseline []M
	policyJob(t, s, func(q *request) {
		// Physical insertion order must not decide ties in the user's plan.
		for _, id := range []string{ids[2], ids[0], ids[1]} {
			q.createTask(M{"id": id, "title": "Synthetic equal priority task", "priority": "HIGH", "manually_created": true})
		}
		q.rebuildPlan()
		baseline = q.rows(`SELECT id,updated_at,ranking_score,ranking_reasons FROM tasks ORDER BY id`)
	})
	checkOrder := func(order string, expected []string) {
		t.Helper()
		items := call(t, s, "GET", "/api/v1/tasks?order="+order, nil, 200).([]any)
		actual := []string{}
		for _, item := range items {
			actual = append(actual, str(M(item.(map[string]any)), "id"))
		}
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("%s order changed on viewing or refresh: %v, want %v", order, actual, expected)
		}
	}
	for _, id := range []string{ids[1], ids[0], ids[2], ids[1]} {
		for _, order := range []string{"rank", "due"} {
			checkOrder(order, ids)
			call(t, s, "GET", "/api/v1/tasks/"+id, nil, 200)
			call(t, s, "PUT", "/api/v1/tasks/"+id+"/viewed", M{}, 200)
			checkOrder(order, ids)
		}
	}
	policyJob(t, s, func(q *request) {
		if after := q.rows(`SELECT id,updated_at,ranking_score,ranking_reasons FROM tasks ORDER BY id`); hash(after) != hash(baseline) {
			t.Fatal("reading or acknowledging tasks rewrote unchanged rankings")
		}
	})
	// A real priority change still moves the task in both sorting modes.
	call(t, s, "PATCH", "/api/v1/tasks/"+ids[2], M{"priority": "CRITICAL"}, 200)
	for _, order := range []string{"rank", "due"} {
		checkOrder(order, []string{ids[2], ids[0], ids[1]})
	}
}
