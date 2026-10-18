package server

import "testing"

func TestReviewDecisionAndMailSnapshot(t *testing.T) {
	s := testServer(t)
	body := M{"category": "mail", "title": "Synthetic message", "payload": M{"recipients": []string{"recipient@example.test"}, "subject": "Synthetic subject", "body": "Synthetic content"}}
	item := call(t, s, "POST", "/api/v1/review", body, 201).(map[string]any)
	id := str(item, "id")
	page := call(t, s, "GET", "/api/v1/review?q=Synthetic", nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 1 {
		t.Fatal("pending mail missing", page)
	}
	approved := call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"status": "APPROVED"}, 200).(map[string]any)
	if approved["status"] != "APPROVED" || obj(approved, "payload")["body"] != "Synthetic content" {
		t.Fatal("snapshot changed", approved)
	}
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"status": "APPROVED"}, 200)
	call(t, s, "POST", "/api/v1/review/"+id+"/decision", M{"status": "REJECTED"}, 409)
	page = call(t, s, "GET", "/api/v1/review", nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 0 {
		t.Fatal("decided item still pending")
	}
	call(t, s, "POST", "/api/v1/review", M{"category": "mail", "title": "Invalid"}, 422)
}
