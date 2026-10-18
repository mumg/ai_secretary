package server

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMTSChatProjectsScopeAndReassignment(t *testing.T) {
	s := testServer(t)
	a := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample A"}, 201).(map[string]any)
	b := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample B"}, 201).(map[string]any)
	call(t, s, "PUT", "/api/v1/external-task-sources/mts_sample", M{"label": "Synthetic chats"}, 200)
	const chat = "11111111-1111-4111-8111-111111111111"
	var doc M
	ragJob(t, s, func(q *request) {
		q.saveMTSChatProjects("mts_sample", string(must(json.Marshal(M{chat: a["id"]}))))
		q.insert("conversation_threads", M{"source_id": "mts_sample", "source_type": "plugin", "thread_external_id": "mts-chat:" + chat, "title": "Synthetic discussion", "summary": "cobalt project notes", "first_event_at": time.Now(), "last_event_at": time.Now()})
		doc = q.one("SELECT * FROM rag_documents WHERE source_id='mts_sample' AND kind='thread'")
		if got := q.ragDocumentProjects(doc); len(got) != 1 || got[0] != a["id"] {
			t.Fatal("wrong initial project", got)
		}
		q.saveMTSChatProjects("mts_sample", string(must(json.Marshal(M{chat: b["id"]}))))
		if got := q.ragDocumentProjects(doc); len(got) != 1 || got[0] != b["id"] {
			t.Fatal("project not reassigned", got)
		}
		for _, tc := range []struct {
			ids  []string
			want int
		}{{[]string{}, 0}, {[]string{str(a, "id")}, 0}, {[]string{str(b, "id")}, 1}} {
			scope, args := q.ragScope(tc.ids, false)
			if got := len(q.rows("SELECT d.id FROM rag_documents d WHERE d.source_id='mts_sample' AND "+scope, args...)); got != tc.want {
				t.Fatalf("project isolation: got %d want %d", got, tc.want)
			}
		}
		q.saveMTSChatProjects("mts_sample", "{}")
		if len(q.rows("SELECT 1 FROM communication_thread_projects WHERE source_id='mts_sample' AND tracked")) != 0 {
			t.Fatal("disabled chat remains tracked")
		}
		if got := q.ragDocumentProjects(doc); len(got) != 1 || got[0] != b["id"] {
			t.Fatal("disabling chat lost history project", got)
		}
	})
	call(t, s, "DELETE", "/api/v1/admin/tags/"+str(b, "id"), nil, 409)
}

func TestMTSChatImportRequiresProject(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "mts_chat_test", "label": "Synthetic chats", "permissions": []string{"conversations.write"}}, 201).(map[string]any)
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample project"}, 201).(map[string]any)
	const chat = "11111111-1111-4111-8111-111111111111"
	source := str(created, "source_id")
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET package_id='mts_link_meetings' WHERE id='mts_chat_test'")
	})
	message := M{"messages": []M{{"external_id": "sample-message", "thread_external_id": "mts-chat:" + chat, "body": "Synthetic project update", "occurred_at": "2026-10-18T10:00:00Z"}}}
	secret := str(created, "secret")
	signedPluginCall(t, s, "mts_chat_test", secret, "project_chat_nonce_0001", message, 409)
	ragJob(t, s, func(q *request) { q.saveMTSChatProjects(source, string(must(json.Marshal(M{chat: project["id"]})))) })
	signedPluginCall(t, s, "mts_chat_test", secret, "project_chat_nonce_0002", message, 202)
	ragJob(t, s, func(q *request) { q.saveMTSChatProjects(source, "{}") })
	signedPluginCall(t, s, "mts_chat_test", secret, "project_chat_nonce_0003", message, 409)
}
