package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestPluginContextIsPrivatePersistentAndBounded(t *testing.T) {
	s := testServer(t)
	first := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "context_a", "label": "Fictional source A", "permissions": []string{"tasks.write"},
	}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "context_b", "label": "Fictional source B", "permissions": []string{"tasks.write"},
	}, 201).(map[string]any)
	a, b := str(first, "secret"), str(second, "secret")
	get := func(id, secret, nonce, key string) map[string]any {
		return signedPluginPathCall(t, s, id, secret, nonce, "context:get", M{"key": key}, 200)
	}
	if get("context_a", a, "context_nonce_000001", "last_sync_at")["found"] != false {
		t.Fatal("missing context was not reported")
	}
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000002", "context:put",
		M{"key": "last_sync_at", "value": "2026-10-05T09:00:00Z"}, 200)
	if got := get("context_a", a, "context_nonce_000003", "last_sync_at"); got["found"] != true || got["value"] != "2026-10-05T09:00:00Z" {
		t.Fatal("context did not survive a separate request", got)
	}
	if get("context_b", b, "context_nonce_000004", "last_sync_at")["found"] != false {
		t.Fatal("context leaked between plugin instances")
	}
	var cipher string
	if err := s.Pool.QueryRow(context.Background(),
		"SELECT value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND key=$2",
		"context_a", "last_sync_at").Scan(&cipher); err != nil || strings.Contains(cipher, "2026-10-05") {
		t.Fatal("plugin context was not encrypted", err)
	}
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000005", "context:put",
		M{"key": "last_sync_at", "value": M{"at": "2026-10-05T10:00:00Z", "count": 2}}, 200)
	value := get("context_a", a, "context_nonce_000006", "last_sync_at")["value"].(map[string]any)
	if value["count"] != float64(2) {
		t.Fatal("updated JSON value was not returned", value)
	}
	if signedPluginPathCall(t, s, "context_a", a, "context_nonce_000007", "context:delete",
		M{"key": "last_sync_at"}, 200)["deleted"] != true ||
		get("context_a", a, "context_nonce_000008", "last_sync_at")["found"] != false {
		t.Fatal("context entry was not deleted")
	}
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000009", "context:put",
		M{"key": "invalid key", "value": 1}, 422)
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000010", "context:put",
		M{"key": "large", "value": strings.Repeat("x", pluginContextMaxValueBytes)}, 422)
	for i := 0; i < pluginContextMaxKeys; i++ {
		signedPluginPathCall(t, s, "context_a", a, fmt.Sprintf("context_nonce_%06d", i+11), "context:put",
			M{"key": fmt.Sprintf("cursor_%03d", i), "value": i}, 200)
	}
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000139", "context:put",
		M{"key": "overflow", "value": true}, 422)
	signedPluginPathCall(t, s, "context_a", a, "context_nonce_000140", "context:put",
		M{"key": "cursor_000", "value": nil}, 200)
	if got := get("context_a", a, "context_nonce_000141", "cursor_000"); got["found"] != true || got["value"] != nil {
		t.Fatal("JSON null was not preserved", got)
	}
}
