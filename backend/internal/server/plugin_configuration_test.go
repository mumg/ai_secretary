package server

import "testing"

func TestPluginAuthenticationSetting(t *testing.T) {
	manifest := M{
		"settings_fields": []any{
			map[string]any{"id": "token", "secret": true, "when": map[string]any{"field": "login_method", "equals": "token"}},
			map[string]any{"id": "scope", "options": []any{map[string]any{"value": "all"}}},
		},
		"auth_flows":     []any{map[string]any{"when": map[string]any{"field": "sso_mode", "equals": "yes"}, "start_url_setting": "login_url"}},
		"resource_rules": []any{map[string]any{"url_setting": "resource_url"}},
	}
	for _, key := range []string{"auth_type", "base_url", "login_method", "sso_mode", "login_url", "resource_url"} {
		if !pluginAuthenticationSetting(manifest, key) {
			t.Errorf("authentication setting %s not recognized", key)
		}
	}
	for _, key := range []string{"monitor_personal_chats", "channel_ids", "scope", "poll_interval_seconds"} {
		if pluginAuthenticationSetting(manifest, key) {
			t.Errorf("data setting %s resets credentials", key)
		}
	}
}
