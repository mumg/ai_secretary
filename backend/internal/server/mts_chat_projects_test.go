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
	ragJob(t, s, func(q *request) { q.saveMTSChatProjects(source, string(must(json.Marshal(M{chat: "root"})))) })
	signedPluginCall(t, s, "mts_chat_test", secret, "project_chat_nonce_0004", message, 202)
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT cardinality(communication_projects($1,$2)) AS total", source, "mts-chat:"+chat)
		if num(row, "total") != 0 {
			t.Fatal("common space retained project scope")
		}
		q.saveMTSChatProjects(source, "{}")
		q.saveMTSChatProjects(source, string(must(json.Marshal(M{chat: "root"}))))
		q.saveMTSChatProjects(source, string(must(json.Marshal(M{chat: project["id"]}))))
	})
	signedPluginCall(t, s, "mts_chat_test", secret, "project_chat_nonce_0005", message, 202)

}

func TestMTSPersonalChatsUseCommonSpaceAndRelationships(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "mts_personal", "label": "Synthetic personal chats", "permissions": []string{"conversations.write"}}, 201).(map[string]any)
	source := str(created, "source_id")
	secret := str(created, "secret")
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample project"}, 201).(map[string]any)
	relationships := M{"managers": []M{{"name": "Вымышленный Руководитель", "emails": []string{"manager@example.test"}}}, "reports": []M{{"name": "Вымышленный Сотрудник", "emails": []string{"report@example.test"}}}}
	call(t, s, "PUT", "/api/v1/relationships", relationships, 200)
	const chat = "11111111-1111-4111-8111-111111111111"
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET package_id='mts_link_meetings' WHERE id='mts_personal'")
		q.tags(source, []any{project["id"]})
		q.saveMTSChatProjects(source, string(must(json.Marshal(M{chat: project["id"]}))))
		q.insert("conversation_threads", M{"source_id": source, "source_type": "plugin", "thread_external_id": "mts-chat:" + chat, "title": "Synthetic personal history", "summary": "Synthetic prior discussion", "first_event_at": time.Now(), "last_event_at": time.Now()})
	})
	signedPluginPathCall(t, s, "mts_personal", secret, "personal_catalog_0001", "context:put", M{"key": "mts_channel_catalog_0", "value": []M{{"id": chat, "name": "Synthetic dialog", "kind": "personal"}}}, 200)
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id=$1 AND kind='thread'", source)
		if len(q.ragDocumentProjects(doc)) != 0 {
			t.Fatal("personal history retained old project")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE origin_document_id=$1 AND project_id IS NULL", doc["id"])) == 0 {
			t.Fatal("personal memory was not recreated in common space")
		}

	})
	message := M{"messages": []M{{"external_id": "personal-message", "thread_external_id": "mts-chat:" + chat, "author": "Вымышленный Руководитель", "body": "Подготовьте вымышленный отчёт.", "occurred_at": "2026-10-18T10:00:00Z"}}}
	signedPluginCall(t, s, "mts_personal", secret, "personal_message_0001", message, 202)
	ragJob(t, s, func(q *request) {
		event := q.one("SELECT * FROM communication_events WHERE source_id=$1", source)
		if str(event, "analysis_state") != "PENDING" {
			t.Fatal("personal chat not queued for automatic analysis")
		}
		payload := q.messageAnalysisContext(event).Payload
		if hash(payload["relationships"]) != hash(relationships) {
			t.Fatal("relationship context missing")
		}
		row := q.one("SELECT cardinality(communication_projects($1,$2)) AS total", source, "mts-chat:"+chat)
		if num(row, "total") != 0 {
			t.Fatal("personal chat inherited a project")
		}
	})
	if err := writePluginConfig(s.pluginSettingsPath("mts_personal"), map[string]string{"monitor_personal_chats": "no"}); err != nil {
		t.Fatal(err)
	}
	signedPluginCall(t, s, "mts_personal", secret, "personal_message_0002", message, 409)
}
