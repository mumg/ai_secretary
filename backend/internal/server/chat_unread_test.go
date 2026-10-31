package server

import (
	"context"
	"testing"
)

func TestChatUnreadResultsPersistAndAcknowledgeExactVersion(t *testing.T) {
	s := testServer(t)
	a := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"title": "Synthetic first conversation"}, 201).(map[string]any))
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic linked task"}, 201).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"title": "Synthetic second conversation", "all_projects": true, "context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	send := func(session M) M {
		return M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic question", "session_id": session["id"]}, 202).(map[string]any))
	}
	first, second := send(a), send(b)
	change := func(id any, status, answer string) {
		t.Helper()
		_, err := s.Pool.Exec(context.Background(), `UPDATE chat_requests SET status=$2,answer=$3,updated_at=now() WHERE id=$1`, id, status, answer)
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(want float64) {
		t.Helper()
		v := M(call(t, s, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
		if num(v, "chat") != want {
			t.Fatalf("unread count: %v, want %v", v, want)
		}
	}
	get := func(id any) M {
		return M(call(t, s, "GET", "/api/v1/chat/requests/"+toString(id), nil, 200).(map[string]any))
	}
	seen := func(id any, rev any) M {
		return M(call(t, s, "PUT", "/api/v1/chat/requests/"+toString(id)+"/viewed", M{"result_revision": rev}, 200).(map[string]any))
	}
	count(0)
	change(first["id"], "PROCESSING", "")
	count(0)
	call(t, s, "POST", "/api/v1/chat/requests/"+str(first, "id")+"/control", M{"action": "pause"}, 200)
	count(0)
	call(t, s, "POST", "/api/v1/chat/requests/"+str(first, "id")+"/control", M{"action": "resume"}, 200)
	change(first["id"], "COMPLETED", "First answer")
	change(second["id"], "FAILED", "")
	count(2)
	// Neither fetching a session nor its history consumes notifications.
	call(t, s, "GET", "/api/v1/chat/requests?session_id="+str(a, "id"), nil, 200)
	sessions := call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true", nil, 200).([]any)
	for _, v := range sessions {
		if num(M(v.(map[string]any)), "unread_count") != 1 {
			t.Fatal(sessions)
		}
	}
	count(2)
	seen(first["id"], 1)
	seen(first["id"], 1)
	count(1)
	if num(get(first["id"]), "read_revision") != 1 {
		t.Fatal("receipt not persisted")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	persisted := M(call(t, restarted, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
	if num(persisted, "chat") != 1 {
		t.Fatal("restart lost unread results", persisted)
	}
	// Activity on the same completed result is not another notification.
	change(first["id"], "COMPLETED", "First answer")
	count(1)
	// Resuming hides the old result; finishing creates a fresh version.
	change(first["id"], "PROCESSING", "")
	count(1)
	change(first["id"], "COMPLETED", "Second answer")
	count(2)
	seen(first["id"], 1)
	count(2)
	seen(first["id"], 999)
	count(2)
	latest := get(first["id"])
	if num(latest, "result_revision") != 2 || num(latest, "read_revision") != 1 {
		t.Fatal(latest)
	}
	seen(first["id"], 2)
	count(1)
	// Refreshing after a successful read keeps the receipt; a corrected result is new.
	latest = get(first["id"])
	if num(latest, "read_revision") != 2 {
		t.Fatal(latest)
	}
	change(first["id"], "COMPLETED", "Corrected answer")
	count(2)
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(b, "id"), nil, 204)
	count(1)
	for _, bad := range []any{nil, 0, -1, 1.5, "1", true, 2147483648.0} {
		call(t, s, "PUT", "/api/v1/chat/requests/"+str(first, "id")+"/viewed", M{"result_revision": bad}, 422)
	}
	call(t, s, "PUT", "/api/v1/chat/requests/"+newID()+"/viewed", M{"result_revision": 1}, 404)
}
