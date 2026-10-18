package server

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

const pluginContextMaxKeys = 128
const pluginContextMaxValueBytes = 64 << 10

var pluginContextKey = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
var mtsChannelID = regexp.MustCompile(`^[a-fA-F0-9-]{16,64}$`)

func pluginContextBody(raw []byte, valueRequired bool) (string, []byte) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil || len(fields) != 1 &&
		!(valueRequired && len(fields) == 2) {
		fail(422, "Invalid plugin context request")
	}
	var key string
	if json.Unmarshal(fields["key"], &key) != nil || !pluginContextKey.MatchString(key) {
		fail(422, "Invalid plugin context key")
	}
	value, hasValue := fields["value"]
	if valueRequired != hasValue || !valueRequired && len(fields) != 1 || valueRequired && len(fields) != 2 {
		fail(422, "Invalid plugin context request")
	}
	if !valueRequired {
		return key, nil
	}
	var compact bytes.Buffer
	if json.Compact(&compact, value) != nil || compact.Len() > pluginContextMaxValueBytes {
		fail(422, "Plugin context value exceeds 64 KiB or is invalid")
	}
	return key, compact.Bytes()
}

func (s *Server) pluginContextRoutes() {
	s.route("POST /api/v1/admin/mts-link/plugins/{plugin}/channel-catalog:refresh", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		row, flow, settings := q.pluginAuthSource(id, "corporate_sso")
		if str(row, "package_id") != "mts_link_meetings" || str(flow, "handler") != "auth.mjs" {
			fail(404, "Channel catalog is unavailable")
		}
		if settings["access_token"] == "" {
			fail(409, "Сначала выполните вход в МТС Линк")
		}
		var saved any
		if rows := q.rows("SELECT value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND key='mts_tokens'", id); len(rows) != 0 {
			plain := must(s.Config.Decrypt(str(rows[0], "value_cipher")))
			if json.Unmarshal([]byte(plain), &saved) != nil {
				fail(500, "Stored plugin tokens are invalid")
			}
		}
		result := q.runPluginAuth(id, row, flow, settings, M{"action": "channels", "tokens": saved})
		raw, ok := result["items"].([]any)
		if !ok || len(raw) > 5000 {
			fail(502, "Invalid MTS Link channel catalog")
		}
		catalog, seen := make([]M, 0, len(raw)), map[string]bool{}
		for _, value := range raw {
			item, valid := value.(map[string]any)
			if !valid || !mtsChannelID.MatchString(str(item, "id")) || seen[str(item, "id")] ||
				clean(str(item, "name")) == "" || len([]rune(str(item, "name"))) > 200 {
				fail(502, "Invalid MTS Link channel catalog")
			}
			seen[str(item, "id")] = true
			catalog = append(catalog, M{"id": item["id"], "name": clean(str(item, "name")), "kind": str(item, "kind")})
		}
		q.mtsPersonalChatScopes(str(row, "source_id"), catalog)
		tokens := obj(result, "tokens")
		for _, key := range []string{"signature", "access", "refresh"} {
			if len(str(tokens, key)) < 8 || len(str(tokens, key)) > 32768 {
				fail(502, "Invalid MTS Link token response")
			}
		}
		cipher := must(json.Marshal(tokens))
		if len(cipher) > pluginContextMaxValueBytes {
			fail(502, "Invalid MTS Link token response")
		}
		q.exec("DELETE FROM plugin_context_entries WHERE plugin_id=$1 AND (key='mts_channel_catalog_count' OR key LIKE 'mts_channel_catalog_%')", id)
		for i := 0; i < len(catalog); i += 50 {
			end := min(i+50, len(catalog))
			chunk := must(json.Marshal(catalog[i:end]))
			q.exec("INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,$2,$3)",
				id, "mts_channel_catalog_"+strconv.Itoa(i/50), must(s.Config.Encrypt(string(chunk))))
		}
		q.exec(`INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,'mts_channel_catalog_count',$2)
			ON CONFLICT(plugin_id,key) DO UPDATE SET value_cipher=excluded.value_cipher,updated_at=now()`,
			id, must(s.Config.Encrypt(strconv.Itoa((len(catalog)+49)/50))))
		q.exec(`INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,'mts_tokens',$2)
			ON CONFLICT(plugin_id,key) DO UPDATE SET value_cipher=excluded.value_cipher,updated_at=now()`,
			id, must(s.Config.Encrypt(string(cipher))))
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"items": catalog}
	})
	s.route("GET /api/v1/admin/mts-link/plugins/{plugin}/channel-catalog", false, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		plugin := q.one("SELECT package_id FROM plugin_installations WHERE id=$1", id)
		if str(plugin, "package_id") != "mts_link_meetings" {
			fail(404, "Channel catalog is unavailable")
		}
		rows := q.rows("SELECT key,value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND (key='mts_channel_catalog_count' OR key LIKE 'mts_channel_catalog_%')", id)
		values := map[string]string{}
		for _, row := range rows {
			values[str(row, "key")] = str(row, "value_cipher")
		}
		count := 0
		if cipher := values["mts_channel_catalog_count"]; cipher != "" {
			plain := must(s.Config.Decrypt(cipher))
			if json.Unmarshal([]byte(plain), &count) != nil || count < 0 || count > 100 {
				fail(500, "Channel catalog count is invalid")
			}
		}
		catalog := []M{}
		for i := 0; i < count; i++ {
			plain := must(s.Config.Decrypt(values["mts_channel_catalog_"+strconv.Itoa(i)]))
			var chunk []M
			if json.Unmarshal([]byte(plain), &chunk) != nil {
				fail(500, "Channel catalog is invalid")
			}
			catalog = append(catalog, chunk...)
		}
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"items": catalog}
	})
	s.route("POST /api/v1/plugins/{plugin}/context:get", true, func(q *request) any {
		plugin, raw := q.signedPlugin("")
		key, _ := pluginContextBody(raw, false)
		rows := q.rows("SELECT value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND key=$2", plugin["id"], key)
		if len(rows) == 0 {
			return M{"found": false}
		}
		plain := must(s.Config.Decrypt(str(rows[0], "value_cipher")))
		var value any
		if json.Unmarshal([]byte(plain), &value) != nil {
			fail(500, "Stored plugin context is invalid")
		}
		return M{"found": true, "value": value}
	})
	s.route("POST /api/v1/plugins/{plugin}/context:put", true, func(q *request) any {
		plugin, raw := q.signedPlugin("")
		key, value := pluginContextBody(raw, true)
		if len(q.rows("SELECT 1 FROM plugin_context_entries WHERE plugin_id=$1 AND key=$2", plugin["id"], key)) == 0 {
			count := q.one("SELECT count(*) AS total FROM plugin_context_entries WHERE plugin_id=$1", plugin["id"])
			if num(count, "total") >= pluginContextMaxKeys {
				fail(422, "Plugin context has reached its 128-key limit")
			}
		}
		if str(plugin, "package_id") == "mts_link_meetings" && strings.HasPrefix(key, "mts_channel_catalog_") && key != "mts_channel_catalog_count" {
			var catalog []M
			if json.Unmarshal(value, &catalog) == nil {
				q.mtsPersonalChatScopes(str(plugin, "source_id"), catalog)
			}
		}
		if str(plugin, "package_id") == "gitlab_resources" && key == "gitlab_project_scopes" {
			q.gitlabProjectScopes(plugin, value)
		}
		cipher := must(s.Config.Encrypt(string(value)))
		q.exec(`INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,$2,$3)
			ON CONFLICT(plugin_id,key) DO UPDATE SET value_cipher=excluded.value_cipher,updated_at=now()`,
			plugin["id"], key, cipher)
		return M{"saved": true}
	})
	s.route("POST /api/v1/plugins/{plugin}/context:delete", true, func(q *request) any {
		plugin, raw := q.signedPlugin("")
		key, _ := pluginContextBody(raw, false)
		deleted, err := q.db.Exec(q.Context, "DELETE FROM plugin_context_entries WHERE plugin_id=$1 AND key=$2", plugin["id"], key)
		check(err)
		return M{"deleted": deleted.RowsAffected() != 0}
	})
}
