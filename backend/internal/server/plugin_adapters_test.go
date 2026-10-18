package server

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

func TestPluginAdapterSharesCredentialsAndPreservesIndependentSources(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	fixture := testSourcePluginPackage(t, "1.0.0", func(m M) {
		capability := m["source_capabilities"].([]M)[0]
		capability["settings_fields"] = []M{
			{"id": "url", "label": "Address", "required": true, "scope": "adapter"},
			{"id": "token", "label": "Token", "required": true, "secret": true},
			{"id": "folder", "label": "Folder", "required": true, "scope": "source"},
		}
		capability["configuration_steps"] = []M{{"id": "connection", "label": "Connection", "fields": []string{"url", "token", "folder"}}}
	})
	uploadSourcePluginPackage(t, s, fixture, 201)
	adapter := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/adapters", M{"capability_id": "pages", "label": "Synthetic adapter"}, 201).(map[string]any)
	aid := str(adapter, "id")
	endpoint := "/api/v1/admin/plugins/" + aid
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"url": "https://wiki.example.org", "token": "synthetic-token-a"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	var ruleCount int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM plugin_resource_rules WHERE plugin_id=$1", aid).Scan(&ruleCount); err != nil || ruleCount != 0 {
		t.Fatal("adapter must not register source rules", ruleCount, err)
	}
	sources := []M{}
	for _, folder := range []string{"folder-a", "folder-b"} {
		source := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{"capability_id": "pages", "adapter_id": aid, "label": folder}, 201).(map[string]any)
		sid := str(source, "id")
		call(t, s, "PUT", "/api/v1/admin/plugins/"+sid+"/settings", M{"values": M{"token": "forbidden-copy"}}, 422)
		call(t, s, "PUT", "/api/v1/admin/plugins/"+sid+"/settings", M{"values": M{"folder": folder}}, 200)
		call(t, s, "POST", "/api/v1/admin/plugins/"+sid+"/configure:complete", M{}, 200)
		sources = append(sources, source)
	}
	first, second := str(sources[0], "id"), str(sources[1], "id")
	assertRules := func(want int) {
		t.Helper()
		if _, err := s.job(context.Background(), func(q *request) bool {
			if got := len(q.activeResourceRules()); got != want {
				t.Errorf("active rules: got %d, want %d", got, want)
			}
			return false
		}); err != nil {
			t.Fatal(err)
		}
	}
	assertRules(2)
	call(t, s, "POST", "/api/v1/admin/plugins/"+first+"/disable", M{}, 200)
	assertRules(1)
	call(t, s, "POST", endpoint+"/disable", M{}, 200)
	assertRules(0)
	call(t, s, "POST", "/api/v1/admin/plugins/"+first+"/enable", M{}, 409)
	call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"url": "https://other.example.org"}}, 409)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"token": "synthetic-token-b"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	assertRules(1)
	for _, source := range sources {
		id := str(source, "id")
		own, err := readPluginConfig(s.pluginSettingsPath(id))
		if err != nil || own["token"] != "" || own["url"] != "" {
			t.Fatal("source stores credentials", err)
		}
		effective, err := s.effectivePluginSettings(context.Background(), s.Pool, id)
		if err != nil || effective["token"] != "synthetic-token-b" || effective["folder"] != own["folder"] {
			t.Fatal("shared credentials not refreshed", err)
		}
	}
	call(t, s, "DELETE", endpoint, nil, 409)
	call(t, s, "DELETE", "/api/v1/admin/plugins/"+first, nil, 204)
	if rows, err := store.Rows(context.Background(), s.Pool, "SELECT id FROM plugin_installations WHERE id=$1 AND adapter_id=$2", second, aid); err != nil || len(rows) != 1 {
		t.Fatal("other source was affected", err)
	}
	assertRules(1)
	call(t, s, "DELETE", "/api/v1/admin/plugins/sample_wiki", nil, 204)
}

func TestAdapterSettingsMigrationIsIdempotentAndPreservesSourceState(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	for _, id := range []string{"legacy_source", "legacy_adapter"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Synthetic connection", "permissions": []string{pluginResourceRead}}, 201)
	}
	manifest := M{"settings_fields": []M{{"id": "base_url"}, {"id": "api_token", "secret": true}, {"id": "project_ids"}}}
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, "UPDATE plugin_installations SET is_adapter=true WHERE id='legacy_adapter'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, "UPDATE plugin_installations SET adapter_id='legacy_adapter',package_manifest=$1 WHERE id='legacy_source'", must(json.Marshal(manifest))); err != nil {
		t.Fatal(err)
	}
	if err := writePluginConfig(s.pluginSettingsPath("legacy_source"), map[string]string{"base_url": "https://gitlab.example.org", "api_token": "synthetic-old", "project_ids": "[\"42\"]"}); err != nil {
		t.Fatal(err)
	}
	// Simulate recovery after the adapter was already written, but the source
	// credentials had not yet been removed. The newer adapter credential wins.
	if err := writePluginConfig(s.pluginSettingsPath("legacy_adapter"), map[string]string{"api_token": "synthetic-new"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		tx, err := s.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if err = s.migrateAdapterSettings(ctx, tx); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	source, err := readPluginConfig(s.pluginSettingsPath("legacy_source"))
	if err != nil || len(source) != 1 || source["project_ids"] != "[\"42\"]" {
		t.Fatal("source selection lost or secrets copied", err)
	}
	adapter, err := readPluginConfig(s.pluginSettingsPath("legacy_adapter"))
	if err != nil || adapter["api_token"] != "synthetic-new" || adapter["base_url"] != "https://gitlab.example.org" {
		t.Fatal("adapter migration lost connection", err)
	}
}

func TestAdapterUpgradeIgnoresSourceScopeChanges(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	archive := func(version string, changed bool) []byte {
		return testSourcePluginPackage(t, version, func(m M) {
			c := m["source_capabilities"].([]M)[0]
			c["settings_fields"] = []M{{"id": "url", "label": "Address", "required": true, "scope": "adapter"}, {"id": "folder", "label": "Folder", "scope": "source"}}
			c["configuration_steps"] = []M{{"id": "connection", "label": "Connection", "fields": []string{"url"}}, {"id": "scope", "label": "Scope", "fields": []string{"folder"}}}
			if changed {
				c["adapter_type"] = "wiki"
				c["settings_fields"] = append(c["settings_fields"].([]M), M{"id": "page", "label": "Page", "scope": "source"})
				c["configuration_steps"].([]M)[1]["fields"] = []string{"folder", "page"}
			}
		})
	}
	uploadSourcePluginPackage(t, s, archive("1.0.0", false), 201)
	a := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/adapters", M{"capability_id": "pages", "label": "Synthetic connection"}, 201).(map[string]any)
	endpoint := "/api/v1/admin/plugins/" + str(a, "id")
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"url": "https://wiki.example.test"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	uploadSourcePluginPackage(t, s, archive("1.0.1", true), 200)
	rows, err := store.Rows(context.Background(), s.Pool, "SELECT enabled,configuration_completed_at,package_manifest FROM plugin_installations WHERE id=$1", a["id"])
	if err != nil || len(rows) != 1 || !boolean(rows[0], "enabled") || rows[0]["configuration_completed_at"] == nil || str(obj(rows[0], "package_manifest"), "adapter_type") != "wiki" {
		t.Fatal("source scope update reset the connection", rows, err)
	}
}

func TestDirectConnectionRestoresSourceAndCredentials(t *testing.T) {
	for _, linked := range []bool{false, true} {
		t.Run(fmt.Sprint(linked), func(t *testing.T) {
			s := testServer(t)
			s.Config.DataDir = t.TempDir()
			ctx := context.Background()
			call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "direct_adapter", "label": "Synthetic direct connection", "permissions": []string{pluginMeetingWrite}}, 201)
			_, err := s.Pool.Exec(ctx, `UPDATE plugin_installations SET is_adapter=true,package_manifest='{"direct_connection":true}' WHERE id='direct_adapter'`)
			if err != nil {
				t.Fatal(err)
			}
			if err := writePluginConfig(s.pluginSettingsPath("direct_adapter"), map[string]string{"access_token": "synthetic-access", "base_url": "https://example.test"}); err != nil {
				t.Fatal(err)
			}
			target := "direct_adapter"
			if linked {
				target = "direct_source"
				call(t, s, "POST", "/api/v1/admin/plugins", M{"id": target, "label": "Synthetic source", "permissions": []string{pluginMeetingWrite}}, 201)
				_, err = s.Pool.Exec(ctx, `UPDATE plugin_installations SET adapter_id='direct_adapter',adapter_settings_migrated=true WHERE id='direct_source'`)
				if err != nil {
					t.Fatal(err)
				}
				if err = writePluginConfig(s.pluginSettingsPath(target), map[string]string{"channel_ids": "[\"sample\"]"}); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				tx, err := s.Pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if err = s.migrateAdapterSettings(ctx, tx); err != nil {
					_ = tx.Rollback(ctx)
					t.Fatal(err)
				}
				if err = tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
			}
			values, err := readPluginConfig(s.pluginSettingsPath(target))
			if err != nil || values["access_token"] != "synthetic-access" || (linked && values["channel_ids"] != "[\"sample\"]") {
				t.Fatal("credentials or selection lost", err)
			}
			var adapter bool
			var parent *string
			if err = s.Pool.QueryRow(ctx, `SELECT is_adapter,adapter_id FROM plugin_installations WHERE id=$1`, target).Scan(&adapter, &parent); err != nil || adapter || parent != nil {
				t.Fatal("source not restored", err)
			}
		})
	}
}

func TestDirectConnectionRejectsAdapterCreation(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	fixture := testSourcePluginPackage(t, "1.0.0", func(m M) { m["source_capabilities"].([]M)[0]["direct_connection"] = true })
	uploadSourcePluginPackage(t, s, fixture, 201)
	listing := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)
	var template M
	for _, raw := range listing["items"].([]any) {
		p := M(raw.(map[string]any))
		if boolean(p, "is_template") {
			template = p
			break
		}
	}
	cap := M(template["source_capabilities"].([]any)[0].(map[string]any))
	body := M{"label": "Synthetic direct source", "capability_id": cap["id"]}
	call(t, s, "POST", "/api/v1/admin/plugins/"+str(template, "id")+"/adapters", body, 422)
	body["adapter_id"] = "synthetic_adapter"
	call(t, s, "POST", "/api/v1/admin/plugins/"+str(template, "id")+"/sources", body, 422)
	delete(body, "adapter_id")
	call(t, s, "POST", "/api/v1/admin/plugins/"+str(template, "id")+"/sources", body, 201)
}
