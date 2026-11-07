package server

import (
	"context"
	"testing"
)

func TestPluginNotificationsAreIdempotentAndDoNotStartLLM(t *testing.T) {
	s := testServer(t)
	p := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "notice_sample", "label": "Synthetic source", "permissions": []string{pluginNotificationsWrite}}, 201).(map[string]any))
	b := M{"stream_key": "sample:1", "external_id": "change:1", "title": "Synthetic update", "body": "A synthetic field changed.", "source_url": "https://example.test/item/1"}
	first := signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "notice_nonce_00001", "notifications:publish", b, 200)
	second := signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "notice_nonce_00002", "notifications:publish", b, 200)
	if first["request_id"] != second["request_id"] || second["duplicate"] != true {
		t.Fatal("duplicate notification", second)
	}
	var status string
	var count int
	check(s.Pool.QueryRow(context.Background(), "SELECT status FROM chat_requests WHERE id=$1", first["request_id"]).Scan(&status))
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM ui_notification_objects WHERE object_id=$1 AND unread", first["request_id"]).Scan(&count))
	if status != "COMPLETED" || count != 1 {
		t.Fatal("notification not ready or not unread", status, count)
	}
	b["body"] = "Changed payload"
	signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "notice_nonce_00003", "notifications:publish", b, 409)
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(first, "session_id"), nil, 200)
	b["body"] = "A synthetic field changed."
	deleted := signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "notice_nonce_00004", "notifications:publish", b, 200)
	if deleted["request_id"] != nil || deleted["duplicate"] != true {
		t.Fatal("deleted chat resurrected", deleted)
	}
}
