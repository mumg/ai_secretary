package server

import (
	"encoding/json"
	"testing"
	"time"
)

func TestGitLabProjectMappingScope(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "gitlab_scope_test", "label": "Synthetic GitLab", "permissions": []string{"tasks.write"}}, 201).(map[string]any)
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Sample project"}, 201).(map[string]any)
	source, secret := str(created, "source_id"), str(created, "secret")
	manifest := M{"settings_fields": []M{{"id": "project_ids", "table": true, "project_mapping": true, "catalog_handler": "catalog.mjs"}, {"id": "group_ids", "table": true, "project_mapping": true, "catalog_handler": "catalog.mjs"}}}
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET package_manifest=$1 WHERE id='gitlab_scope_test'", string(must(json.Marshal(manifest))))
	})
	call(t, s, "PUT", "/api/v1/admin/plugins/gitlab_scope_test/settings", M{"values": M{"project_ids": string(must(json.Marshal(M{"42": project["id"]}))), "group_ids": `{"17":"root"}`}}, 200)
	call(t, s, "PUT", "/api/v1/admin/plugins/gitlab_scope_test/settings", M{"values": M{"project_ids": `{"42":"11111111-1111-4111-8111-111111111111"}`}}, 422)
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET package_id='gitlab_resources' WHERE id='gitlab_scope_test'")
		q.tags(source, []any{project["id"]})
	})
	save := func(direct, groups M) {
		t.Helper()
		checkErr := writePluginConfig(s.pluginSettingsPath("gitlab_scope_test"), map[string]string{"project_ids": string(must(json.Marshal(direct))), "group_ids": string(must(json.Marshal(groups)))})
		if checkErr != nil {
			t.Fatal(checkErr)
		}
	}
	save(M{"42": project["id"]}, M{"17": "root"})
	signedPluginPathCall(t, s, "gitlab_scope_test", secret, "gitlab_scopes_nonce_01", "context:put", M{"key": "gitlab_project_scopes", "value": M{"42": project["id"], "43": "root"}}, 200)
	ragJob(t, s, func(q *request) {
		for _, tc := range []struct {
			id    string
			total int
		}{{"gitlab:42:mr:1", 1}, {"gitlab:43:issue:2", 0}, {"gitlab:44:issue:3", 1}} {
			if got := num(q.one("SELECT cardinality(communication_projects($1,$2)) AS total", source, tc.id), "total"); got != float64(tc.total) {
				t.Fatalf("wrong scope for %s: %v", tc.id, got)
			}
		}
		q.insert("conversation_threads", M{"source_id": source, "source_type": "plugin", "thread_external_id": "gitlab:42:mr:1", "title": "Synthetic MR", "summary": "Synthetic project notes", "first_event_at": time.Now(), "last_event_at": time.Now()})
	})
	signedPluginPathCall(t, s, "gitlab_scope_test", secret, "gitlab_scopes_nonce_02", "context:put", M{"key": "gitlab_project_scopes", "value": M{"42": "root"}}, 409)
	save(M{"42": "root"}, M{})
	signedPluginPathCall(t, s, "gitlab_scope_test", secret, "gitlab_scopes_nonce_03", "context:put", M{"key": "gitlab_project_scopes", "value": M{"42": "root"}}, 200)
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE source_id=$1 AND kind='thread'", source)
		if len(q.ragDocumentProjects(doc)) != 0 {
			t.Fatal("existing result retained old project")
		}
		if len(q.rows("SELECT id FROM memory_entries WHERE origin_document_id=$1 AND project_id IS NULL", doc["id"])) == 0 {
			t.Fatal("memory not moved to common space")
		}
	})
}

func TestGitLabProjectMappingValidation(t *testing.T) {
	field := M{"project_mapping": true, "catalog_handler": "catalog.mjs"}
	for _, value := range []string{`{"42":"root"}`, `{"17":"11111111-1111-4111-8111-111111111111"}`, `["42"]`, `{}`} {
		if !validPluginSettingTable(field, value) {
			t.Fatal("valid selection rejected", value)
		}
	}
	for _, value := range []string{`{"42":"bad"}`, `{"42":true}`, `null`} {
		if validPluginSettingTable(field, value) {
			t.Fatal("invalid selection accepted", value)
		}
	}
	if gitlabSelectionScopes(`["17"]`)["17"] != "root" {
		t.Fatal("legacy selection lost")
	}
}
