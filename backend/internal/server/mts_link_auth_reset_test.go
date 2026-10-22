package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mtsResetFixture(t *testing.T) (*Server, string) {
	t.Helper()
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	path := filepath.Join(t.TempDir(), "synthetic.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/mts_link/build_plugin.py", "--output", path).CombinedOutput(); err != nil {
		t.Fatalf("synthetic package: %v: %s", err, output)
	}
	uploadSourcePluginPackage(t, s, must(os.ReadFile(path)), 201)
	p := call(t, s, "POST", "/api/v1/admin/plugins/mts_link_meetings/sources", M{"capability_id": "transcripts", "label": "Synthetic source"}, 201).(map[string]any)
	id := str(p, "id")
	settings := map[string]string{"base_url": "https://gw.mts-link.ru", "access_token": "synthetic-access", "refresh_token": "synthetic-refresh", "monitor_personal_chats": "no", "chat_projects": `{"11111111-1111-4111-8111-111111111111":"root"}`, "initial_sync_days": "30"}
	check(writePluginConfig(s.pluginSettingsPath(id), settings))
	policyJob(t, s, func(q *request) {
		q.saveMTSChatProjects(str(p, "source_id"), settings["chat_projects"])
		for _, key := range []string{"mts_tokens", "mts_channel_catalog_0", "mts_sync_cursor"} {
			q.exec("INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,$2,$3)", id, key, must(s.Config.Encrypt(`{"synthetic":true}`)))
		}
		q.createEvent(M{"source_id": p["source_id"], "source_type": "plugin", "external_id": "synthetic-event", "thread_external_id": "mts-chat:11111111-1111-4111-8111-111111111111", "event_type": "message", "direction": "INCOMING", "body": "Synthetic imported message", "occurred_at": q.now(), "content_hash": "synthetic"})
	})
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
	return s, id
}

func TestMTSLinkAuthorizationResetPreservesDataSettingsAndOtherContext(t *testing.T) {
	s, id := mtsResetFixture(t)
	before := must(readPluginConfig(s.pluginSettingsPath(id)))
	var secret string
	check(s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", id).Scan(&secret))
	endpoint := "/api/v1/admin/mts-link/authorization:reset"
	for _, body := range []M{{}, {"confirm": false}, {"confirm": true, "source_id": "arbitrary"}} {
		call(t, s, "POST", endpoint, body, 422)
		if !reflect.DeepEqual(before, must(readPluginConfig(s.pluginSettingsPath(id)))) {
			t.Fatal("unconfirmed reset changed configuration")
		}
	}
	response := call(t, s, "POST", endpoint, M{"confirm": true}, 200).(map[string]any)
	if response["reset"] != true || response["reauthorization_required"] != true || strings.Contains(string(must(json.Marshal(response))), "synthetic") {
		t.Fatal("invalid reset response")
	}
	delete(before, "access_token")
	delete(before, "refresh_token")
	if !reflect.DeepEqual(before, must(readPluginConfig(s.pluginSettingsPath(id)))) {
		t.Fatal("unrelated settings changed")
	}
	policyJob(t, s, func(q *request) {
		plugin := q.one("SELECT * FROM plugin_installations WHERE id=$1", id)
		if boolean(plugin, "enabled") || plugin["configuration_completed_at"] != nil || plugin["secret_encrypted"] != secret {
			t.Fatal("source still active or signing identity changed")
		}
		if boolean(q.get("communication_sources", plugin["source_id"]), "enabled") || len(q.rows("SELECT 1 FROM plugin_context_entries WHERE plugin_id=$1 AND key='mts_tokens'", id)) != 0 {
			t.Fatal("source or token cache still active")
		}
		if len(q.rows("SELECT 1 FROM plugin_context_entries WHERE plugin_id=$1", id)) != 2 || len(q.rows("SELECT 1 FROM communication_events WHERE source_id=$1", plugin["source_id"])) != 1 || len(q.rows("SELECT 1 FROM communication_thread_projects WHERE source_id=$1 AND tracked", plugin["source_id"])) != 1 {
			t.Fatal("imported data, chat selection, cursor or catalog removed")
		}
	})
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 422)
	// Repeating an explicitly confirmed reset is safe and leaves data intact.
	call(t, s, "POST", endpoint, M{"confirm": true}, 200)
}

func TestMTSLinkAuthorizationResetRefusesAmbiguityAndInvalidConfig(t *testing.T) {
	s, id := mtsResetFixture(t)
	endpoint := "/api/v1/admin/mts-link/authorization:reset"
	other := call(t, s, "POST", "/api/v1/admin/plugins/mts_link_meetings/sources", M{"capability_id": "transcripts", "label": "Synthetic second source"}, 201).(map[string]any)
	before := must(readPluginConfig(s.pluginSettingsPath(id)))
	call(t, s, "POST", endpoint, M{"confirm": true}, 409)
	if !reflect.DeepEqual(before, must(readPluginConfig(s.pluginSettingsPath(id)))) {
		t.Fatal("ambiguous reset selected an account")
	}
	policyJob(t, s, func(q *request) { q.exec("DELETE FROM plugin_installations WHERE id=$1", other["id"]) })
	check(os.WriteFile(s.pluginSettingsPath(id), []byte(`{"access_token":42}`), 0600))
	call(t, s, "POST", endpoint, M{"confirm": true}, 409)
	policyJob(t, s, func(q *request) {
		if !boolean(q.one("SELECT * FROM plugin_installations WHERE id=$1", id), "enabled") || len(q.rows("SELECT 1 FROM plugin_context_entries WHERE plugin_id=$1 AND key='mts_tokens'", id)) != 1 {
			t.Fatal("failed reset mutated source state")
		}
	})
}
