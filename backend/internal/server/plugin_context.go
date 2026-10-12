package server

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
)

const pluginContextMaxKeys = 128
const pluginContextMaxValueBytes = 64 << 10

var pluginContextKey = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)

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
			if json.Unmarshal([]byte(plain), &count) != nil || count < 0 || count > 50 {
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
