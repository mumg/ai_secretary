package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestPreconfiguredPluginSourceBeforeAndAfterPackageInstallation(t *testing.T) {
	for _, packageFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "configuration_first", true: "package_first"}[packageFirst], func(t *testing.T) {
			s := testServer(t)
			s.Config.DataDir = t.TempDir()
			packageBytes := testSourcePluginPackage(t, "1.0.0", nil)
			if packageFirst {
				uploadSourcePluginPackage(t, s, packageBytes, 201)
			}
			s.Config.Preconfiguration = config.Preconfiguration{SchemaVersion: 1,
				Sources: []config.SourceDefaults{{ID: "fictional_wiki", Label: "Fictional wiki",
					SourceType: "plugin", PackageID: "sample_wiki", CapabilityID: "pages",
					Settings: config.Object{"url": "https://wiki.example.test"}}},
				SetupWizard: config.SetupWizard{Steps: []config.SetupStep{
					{Widgets: []string{"source:fictional_wiki"}, Instructions: "Connect wiki"},
					{Widgets: []string{"llm"}, Instructions: "Connect model"},
				}},
			}
			if err := s.PreparePreconfiguration(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !packageFirst {
				uploadSourcePluginPackage(t, s, packageBytes, 201)
			}
			items := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
			var instance map[string]any
			for _, raw := range items {
				item := raw.(map[string]any)
				if item["source_id"] == "fictional_wiki" {
					instance = item
				}
			}
			if instance == nil || instance["package_id"] != "sample_wiki" ||
				instance["capability_id"] != "pages" || instance["configuration_complete"] != false {
				t.Fatal("file-backed plugin instance was not prepared", instance)
			}
			id := instance["id"].(string)
			settings, err := os.ReadFile(s.pluginSettingsPath(id))
			if err != nil {
				t.Fatal(err)
			}
			var values map[string]string
			if err := json.Unmarshal(settings, &values); err != nil || values["url"] != "https://wiki.example.test" {
				t.Fatal("initial plugin settings were not saved", err)
			}
			call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{
				"values": M{"url": "https://wiki-user.example.test"}}, 200)
			if err := s.PreparePreconfiguration(context.Background()); err != nil {
				t.Fatal(err)
			}
			settings, err = os.ReadFile(s.pluginSettingsPath(id))
			if err != nil || json.Unmarshal(settings, &values) != nil || values["url"] != "https://wiki-user.example.test" {
				t.Fatal("user-edited plugin setting was overwritten", err)
			}
		})
	}
}

func TestMTSLinkPreconfigurationOpensPluginWizardWithoutTokens(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	s.Config.Preconfiguration = config.Preconfiguration{SchemaVersion: 1,
		Sources: []config.SourceDefaults{{ID: "fictional_meetings", Label: "Fictional meetings",
			SourceType: "plugin", PackageID: "mts_link_meetings", CapabilityID: "transcripts",
			Settings: config.Object{"base_url": "https://gw.mts-link.ru", "monitor_personal_chats": "yes", "channel_ids": "[]"}}},
		SetupWizard: config.SetupWizard{Steps: []config.SetupStep{
			{Widgets: []string{"source:fictional_meetings"}, Instructions: "Connect meetings"},
			{Widgets: []string{"llm"}, Instructions: "Connect model"},
		}},
	}
	if err := s.PreparePreconfiguration(context.Background()); err != nil {
		t.Fatal(err)
	}
	packagePath := filepath.Join(t.TempDir(), "mts_link.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/mts_link/build_plugin.py", "--output", packagePath).CombinedOutput(); err != nil {
		t.Fatalf("build MTS Link plugin: %v: %s", err, output)
	}
	packageBytes, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packageBytes, 201)
	items := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	var source map[string]any
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["source_id"] == "fictional_meetings" {
			source = item
		}
	}
	if source == nil || source["configuration_complete"] != false || source["auth_configured"] != false ||
		source["settings_values"].(map[string]any)["base_url"] != "https://gw.mts-link.ru" {
		t.Fatal("MTS Link source is not waiting for SSO", source)
	}
	wizard := call(t, s, "GET", "/api/v1/admin/setup-wizard", nil, 200).(map[string]any)
	if wizard["required"] != true || len(wizard["steps"].([]any)) != 2 {
		t.Fatal("MTS Link setup step is missing", wizard)
	}
}

func TestPreconfiguredMTSLinkReusesUnconfiguredLegacySource(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	s.Config.Preconfiguration = config.Preconfiguration{SchemaVersion: 1,
		Sources: []config.SourceDefaults{{ID: "fictional_meetings", Label: "Fictional meetings",
			SourceType: "plugin", PackageID: "mts_link_meetings", CapabilityID: "transcripts",
			Settings: config.Object{"base_url": "https://gw.mts-link.ru"}}},
	}
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO communication_sources
		(id,label,source_type,enabled,settings,preconfigured) VALUES
		('fictional_meetings','Fictional meetings','mts_link',false,'{}',true)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PreparePreconfiguration(context.Background()); err != nil {
		t.Fatal(err)
	}
	packagePath := filepath.Join(t.TempDir(), "mts_link.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/mts_link/build_plugin.py", "--output", packagePath).CombinedOutput(); err != nil {
		t.Fatalf("build MTS Link plugin: %v: %s", err, output)
	}
	packageBytes, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packageBytes, 201)
	var sourceType string
	if err := s.Pool.QueryRow(context.Background(), "SELECT source_type FROM communication_sources WHERE id='fictional_meetings'").Scan(&sourceType); err != nil || sourceType != "plugin" {
		t.Fatalf("legacy source not converted: %s: %v", sourceType, err)
	}
}

func TestMTSLinkChatSelectionPreservesAuthorization(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	packagePath := filepath.Join(t.TempDir(), "mts_link.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/mts_link/build_plugin.py", "--output", packagePath).CombinedOutput(); err != nil {
		t.Fatalf("build plugin: %v: %s", err, output)
	}
	packageBytes, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packageBytes, 201)
	created := call(t, s, "POST", "/api/v1/admin/plugins/mts_link_meetings/sources", M{"capability_id": "transcripts", "label": "Synthetic meetings"}, 201).(map[string]any)
	id := str(created, "id")
	endpoint := "/api/v1/admin/plugins/" + id
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://gw.mts-link.ru"}}, 200)
	// Reproduce the credentials persisted by a successful SSO exchange.
	values, err := readPluginConfig(s.pluginSettingsPath(id))
	if err != nil {
		t.Fatal(err)
	}
	values["access_token"] = "synthetic-access-token"
	values["refresh_token"] = "synthetic-refresh-token"
	if err := writePluginConfig(s.pluginSettingsPath(id), values); err != nil {
		t.Fatal(err)
	}
	for _, personal := range []string{"yes", "no", "yes"} {
		call(t, s, "PUT", endpoint+"/settings", M{"values": M{"monitor_personal_chats": personal, "channel_ids": `["sample-channel-one","sample-channel-two"]`}}, 200)
		saved, err := readPluginConfig(s.pluginSettingsPath(id))
		if err != nil || saved["access_token"] != values["access_token"] || saved["refresh_token"] != values["refresh_token"] {
			t.Fatal("chat selection erased SSO credentials", err)
		}
		call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
		call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	}
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://gateway.example.test"}}, 200)
	saved, err := readPluginConfig(s.pluginSettingsPath(id))
	if err != nil || saved["access_token"] != "" || saved["refresh_token"] != "" {
		t.Fatal("changing gateway retained credentials", err)
	}
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 422)
}
