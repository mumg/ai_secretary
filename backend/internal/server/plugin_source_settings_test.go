package server

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestLegacyConnectionsBecomeIndependentSources(t *testing.T) {
	for _, active := range []bool{true, false} {
		name := "active"
		if !active {
			name = "disabled"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			s.Config.DataDir = t.TempDir()
			parent := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "legacy_connection", "label": "Synthetic legacy connection", "permissions": []string{pluginResourceRead}}, 201).(map[string]any)
			child := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "legacy_source", "label": "Synthetic existing source", "permissions": []string{pluginResourceRead}}, 201).(map[string]any)
			manifest := M{"settings_fields": []M{{"id": "base_url"}, {"id": "api_token", "secret": true}, {"id": "folder"}}}
			policyJob(t, s, func(q *request) {
				q.exec(`UPDATE plugin_installations SET is_adapter=true,enabled=$2,configuration_completed_at=now(),package_manifest=$3 WHERE id=$1`, parent["id"], active, workflowJSON(manifest))
				q.exec(`UPDATE plugin_installations SET adapter_id=$2,enabled=true,configuration_completed_at=now(),package_manifest=$3 WHERE id=$1`, child["id"], parent["id"], workflowJSON(manifest))
			})
			check(writePluginConfig(s.pluginSettingsPath("legacy_connection"), map[string]string{"base_url": "https://wiki.example.test", "api_token": "synthetic-secret"}))
			check(writePluginConfig(s.pluginSettingsPath("legacy_source"), map[string]string{"folder": "synthetic-folder"}))
			for i := 0; i < 2; i++ {
				call(t, s, "GET", "/api/v1/admin/plugins", nil, 200)
				values, err := readPluginConfig(s.pluginSettingsPath("legacy_source"))
				check(err)
				if values["api_token"] != "synthetic-secret" || values["folder"] != "synthetic-folder" || values["base_url"] != "https://wiki.example.test" {
					t.Fatal("source lost credentials or settings")
				}
				policyJob(t, s, func(q *request) {
					if num(q.one(`SELECT count(*) AS n FROM plugin_installations WHERE is_adapter OR adapter_id IS NOT NULL`), "n") != 0 {
						t.Fatal("separate connections remain")
					}
					row := q.one(`SELECT * FROM plugin_installations WHERE id='legacy_source'`)
					if boolean(row, "enabled") != active || row["source_id"] != child["source_id"] {
						t.Fatal("source identity or enable state changed")
					}
				})
			}
			response := httptest.NewRecorder()
			s.ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/admin/plugins/sample_wiki/adapters", nil))
			if response.Code != 404 {
				t.Fatal("legacy connection creation is still available")
			}
		})
	}
}
func TestLegacyConfluenceTrackingScopesPreserveProjects(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	plugin := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "legacy_wiki", "label": "Synthetic wiki", "permissions": []string{pluginDocumentWrite}}, 201).(map[string]any)
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic project"}, 201).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE plugin_installations SET package_id='confluence_resources' WHERE id=$1`, plugin["id"])
		q.tags(str(plugin, "source_id"), []any{project["id"]})
	})
	check(writePluginConfig(s.pluginSettingsPath("legacy_wiki"), map[string]string{"scope_type": "page", "root_page_id": "42", "personal_token": "synthetic-secret"}))
	call(t, s, "GET", "/api/v1/admin/plugins", nil, 200)
	config, err := readPluginConfig(s.pluginSettingsPath("legacy_wiki"))
	check(err)
	scopes, ok := decodeConfluenceScopes(config["tracking_scopes"])
	if !ok || len(scopes) != 1 || scopes[0].ID != "42" || scopes[0].ProjectID != str(project, "id") || config["personal_token"] != "synthetic-secret" {
		t.Fatal("Confluence scope migration lost page or project")
	}
	// Migration is repeatable and never needs access to the external server.
	tx := must(s.Pool.Begin(context.Background()))
	defer tx.Rollback(context.Background())
	check(s.migrateLegacySourceSettings(context.Background(), tx))
	check(tx.Commit(context.Background()))
}
