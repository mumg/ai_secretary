package server

import "testing"

func TestPluginConversationTitlesPreserveContentSourceAndAnalysis(t *testing.T) {
	s := testServer(t)
	plugin := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_titles", "label": "Synthetic titles", "permissions": []string{"conversations.write"}}, 201).(map[string]any)
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_other", "label": "Synthetic other", "permissions": []string{"conversations.write"}}, 201).(map[string]any)
	message := M{"external_id": "synthetic-message", "thread_external_id": "synthetic-thread", "subject": "synthetic.login", "body": "Neutral synthetic message", "occurred_at": "2026-10-20T10:00:00Z"}
	for _, plugin := range []M{M(plugin), M(other)} {
		signedPluginCall(t, s, str(plugin, "id"), str(plugin, "secret"), "synthetic_titles_ingest_01", M{"messages": []M{message}}, 202)
	}
	var before string
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE communication_events SET analysis_state='COMPLETED'")
		q.exec("UPDATE conversation_threads SET summary='Synthetic summary',summarized_at=now()")
		before = hash(q.rows("SELECT id,body,content_hash,analysis_state FROM communication_events ORDER BY id"))
	})
	packet := M{"messages": []M{}, "titles": []M{{"thread_external_id": "synthetic-thread", "title": "Plugin-defined display title"}, {"thread_external_id": "unknown-thread", "title": "Ignored title"}}}
	result := signedPluginCall(t, s, str(plugin, "id"), str(plugin, "secret"), "synthetic_titles_refresh_01", packet, 202)
	if num(M(result), "renamed") != 1 || num(M(result), "updated") != 0 {
		t.Fatal("not a metadata-only update", result)
	}
	policyJob(t, s, func(q *request) {
		if hash(q.rows("SELECT id,body,content_hash,analysis_state FROM communication_events ORDER BY id")) != before {
			t.Fatal("title update changed contents or analysis")
		}
		thread := q.one("SELECT * FROM conversation_threads WHERE source_id=$1", plugin["source_id"])
		event := q.one("SELECT subject FROM communication_events WHERE source_id=$1", plugin["source_id"])
		doc := q.one("SELECT title FROM rag_documents WHERE kind='thread' AND origin_id=$1", str(thread, "id"))
		if thread["title"] != "Plugin-defined display title" || event["subject"] != thread["title"] || doc["title"] != thread["title"] {
			t.Fatal("host did not preserve plugin title", thread["title"], event, doc)
		}
		if q.one("SELECT title FROM conversation_threads WHERE source_id=$1", other["source_id"])["title"] != "synthetic.login" {
			t.Fatal("changed another source")
		}
	})
	result = signedPluginCall(t, s, str(plugin, "id"), str(plugin, "secret"), "synthetic_titles_refresh_02", packet, 202)
	if num(M(result), "renamed") != 0 {
		t.Fatal("title refresh not idempotent")
	}
	signedPluginCall(t, s, str(plugin, "id"), str(plugin, "secret"), "synthetic_titles_invalid_01", M{"messages": []M{}, "titles": []M{{"thread_external_id": "synthetic-thread", "title": "First"}, {"thread_external_id": "synthetic-thread", "title": "Second"}}}, 422)
}
