package server

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

const pluginConversationWrite = "conversations.write"
const pluginTaskWrite = "tasks.write"

var pluginNonce = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func pluginSecret() string {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(key[:])
}

func pluginPermissions(value any) []string {
	items, ok := value.([]any)
	if !ok || len(items) == 0 || len(items) > 3 {
		fail(422, "Invalid plugin permissions")
	}
	seen := map[string]bool{}
	permissions := []string{}
	for _, item := range items {
		permission, ok := item.(string)
		if !ok || (permission != pluginConversationWrite && permission != pluginTaskWrite && permission != "auth.interactive") || seen[permission] {
			fail(422, "Invalid plugin permission")
		}
		seen[permission] = true
		permissions = append(permissions, permission)
	}
	return permissions
}

func pluginPublic(row M) M {
	public := M{"id": row["id"], "source_id": row["source_id"], "label": row["label"],
		"permissions": row["permissions"], "enabled": row["enabled"], "created_at": row["created_at"],
		"package_version": row["package_version"], "package_sha256": row["package_sha256"],
		"runtime_state": row["runtime_state"], "runtime_error": row["runtime_error"]}
	public["settings_fields"] = obj(row, "package_manifest")["settings_fields"]
	public["auth_flows"] = obj(row, "package_manifest")["auth_flows"]
	return public
}

const pluginListColumns = "p.id,p.source_id,p.secret_encrypted,p.permissions,p.enabled,p.created_at,p.package_version,p.package_sha256,p.package_manifest,p.runtime_state,p.runtime_error,s.label"

func (s *Server) pluginSettingsPath(id string) string {
	return filepath.Join(s.Config.DataDir, "plugin-configs", id+".json")
}

func (s *Server) pluginSettingsConfigured(id string) bool {
	_, err := os.Stat(s.pluginSettingsPath(id))
	return err == nil
}

func (s *Server) pluginAuthConfigured(id string, flows []any) bool {
	var settings map[string]string
	content, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil || json.Unmarshal(content, &settings) != nil {
		return false
	}
	for _, raw := range flows {
		flow, ok := raw.(map[string]any)
		if ok && (settings[str(M(flow), "credential_field")] != "" ||
			settings[str(M(flow), "cookie_field")] != "") {
			return true
		}
	}
	return false
}

func (q *request) pluginSource(id, label, adopt string) string {
	if adopt != "" {
		if !sourceID.MatchString(adopt) {
			fail(422, "Invalid adopted source ID")
		}
		rows := q.rows("SELECT source_type FROM communication_sources WHERE id=$1 FOR UPDATE", adopt)
		if len(rows) != 0 {
			if rows[0]["source_type"] != "external_tasks" {
				fail(409, "Only an external task source can be adopted")
			}
			if len(q.rows("SELECT id FROM plugin_installations WHERE source_id=$1", adopt)) != 0 {
				fail(409, "Source is already assigned to a plugin")
			}
			return adopt
		}
	}
	source := "plugin_" + id
	// A deleted plugin leaves its source row to preserve imported conversations.
	// Reinstallation revives that row without granting access to any other type.
	rows := must(store.Rows(q.Context, q.db,
		"SELECT coalesce(source_type,'') AS source_type,configuration_deleted FROM communication_sources WHERE id=$1 FOR UPDATE", source))
	if len(rows) == 0 {
		q.exec(`INSERT INTO communication_sources(id,label,source_type,enabled,settings)
			VALUES($1,$2,'plugin',true,'{}')`, source, label)
	} else if str(rows[0], "source_type") == "plugin" && boolean(rows[0], "configuration_deleted") {
		q.exec("UPDATE communication_sources SET label=$2,enabled=true,configuration_deleted=false,updated_at=now() WHERE id=$1", source, label)
	} else {
		fail(409, "Plugin ID already exists")
	}
	return source
}

// Signed requests use the exact HTTP method, escaped request path, timestamp,
// nonce and SHA-256 of the raw JSON body. A nonce can be committed only once.
func (q *request) signedPlugin(permission string) (M, []byte) {
	id := q.r.PathValue("plugin")
	if !sourceID.MatchString(id) {
		fail(404, "Plugin not found")
	}
	plugin := q.one(`SELECT `+pluginListColumns+` FROM plugin_installations p
		JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1 FOR UPDATE OF p`, id)
	if !boolean(plugin, "enabled") {
		fail(403, "Plugin is disabled")
	}
	source := q.one("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", plugin["source_id"])
	if !boolean(source, "enabled") || (str(source, "source_type") != "plugin" &&
		!(permission == pluginTaskWrite && str(source, "source_type") == "external_tasks")) {
		fail(403, "Plugin source is disabled")
	}
	allowed := false
	for _, p := range stringsArray(plugin["permissions"]) {
		allowed = allowed || p == permission
	}
	if !allowed {
		fail(403, "Plugin permission denied")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(q.w, q.r.Body, 8<<20))
	if err != nil {
		fail(413, "Plugin request body is too large")
	}
	timestampText := q.r.Header.Get("X-Plugin-Timestamp")
	nonce := q.r.Header.Get("X-Plugin-Nonce")
	signature, err := hex.DecodeString(q.r.Header.Get("X-Plugin-Signature"))
	seconds, parseErr := strconv.ParseInt(timestampText, 10, 64)
	if err != nil || len(signature) != sha256.Size || parseErr != nil || !pluginNonce.MatchString(nonce) ||
		seconds < time.Now().Add(-5*time.Minute).Unix() || seconds > time.Now().Add(5*time.Minute).Unix() {
		fail(401, "Invalid plugin signature")
	}
	secret := must(q.server.Config.Decrypt(str(plugin, "secret_encrypted")))
	digest := sha256.Sum256(raw)
	canonical := strings.Join([]string{timestampText, nonce, q.r.Method, q.r.URL.EscapedPath(), hex.EncodeToString(digest[:])}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(canonical))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		fail(401, "Invalid plugin signature")
	}
	q.exec("DELETE FROM plugin_request_nonces WHERE expires_at<now()")
	var inserted int
	check(q.db.QueryRow(q.Context, `WITH nonce AS (INSERT INTO plugin_request_nonces(plugin_id,nonce,expires_at)
		VALUES ($1,$2,now()+interval '10 minutes') ON CONFLICT DO NOTHING RETURNING 1)
		SELECT count(*) FROM nonce`, id, nonce).Scan(&inserted))
	if inserted != 1 {
		fail(409, "Plugin request replayed")
	}
	return plugin, raw
}

func (s *Server) pluginRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/status", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body M
		if json.Unmarshal(raw, &body) != nil || body == nil {
			fail(422, "Invalid plugin status")
		}
		enum(body, "status", "OK", "BUSY", "DEGRADED", "ERROR", "UNKNOWN")
		if body["status"] == nil {
			fail(422, "status is required")
		}
		if body["message"] != nil {
			textField(body, "message", 0, 2000, false)
		}
		body["label"] = plugin["label"]
		body["component_type"] = "external_loader"
		body["ttl_seconds"] = 120
		return q.component("plugin-"+str(plugin, "id"), body)
	})
	s.route("POST /api/v1/plugins/{plugin}/tasks:batch", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body M
		if json.Unmarshal(raw, &body) != nil || body == nil {
			fail(422, "Invalid task batch")
		}
		source := q.one("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", plugin["source_id"])
		return q.ingestExternalTasks(source, body, true)
	})
	s.route("GET /api/v1/admin/plugins", false, func(q *request) any {
		items := []M{}
		for _, row := range q.rows(`SELECT ` + pluginListColumns + ` FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id ORDER BY p.id`) {
			item := pluginPublic(row)
			item["settings_configured"] = s.pluginSettingsConfigured(str(row, "id"))
			if flows, ok := item["auth_flows"].([]any); ok && len(flows) > 0 {
				item["auth_configured"] = s.pluginAuthConfigured(str(row, "id"), flows)
			}
			items = append(items, item)
		}
		return M{"items": items}
	})
	s.route("PUT /api/v1/admin/plugins/{plugin}/settings", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		row := q.one("SELECT package_manifest FROM plugin_installations WHERE id=$1", id)
		fields, ok := obj(row, "package_manifest")["settings_fields"].([]any)
		if !ok || len(fields) == 0 {
			fail(409, "Plugin has no settings")
		}
		body := q.body()
		values, ok := body["values"].(map[string]any)
		if !ok {
			fail(422, "Invalid plugin settings")
		}
		allowed := map[string]bool{}
		for _, field := range fields {
			allowed[str(M(field.(map[string]any)), "id")] = true
		}
		path := s.pluginSettingsPath(id)
		current := map[string]string{}
		if saved, err := os.ReadFile(path); err == nil {
			if json.Unmarshal(saved, &current) != nil {
				fail(409, "Stored plugin settings are invalid")
			}
		} else if !os.IsNotExist(err) {
			fail(500, "Cannot read plugin settings")
		}
		for key, value := range values {
			setting, valid := value.(string)
			if !allowed[key] || !valid || len(setting) > 65536 {
				fail(422, "Invalid plugin setting")
			}
			if setting != "" {
				current[key] = setting
			}
		}
		if len(current) == 0 {
			fail(422, "At least one setting is required")
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		temp, err := os.CreateTemp(filepath.Dir(path), id+"-*.json")
		if err != nil {
			fail(500, "Cannot save plugin settings")
		}
		defer os.Remove(temp.Name())
		defer temp.Close()
		_ = temp.Chmod(0600)
		encoded, _ := json.Marshal(current)
		if _, err = temp.Write(encoded); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		if err = temp.Close(); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		if err = os.Rename(temp.Name(), path); err != nil {
			fail(500, "Cannot save plugin settings")
		}
		return M{"id": id, "settings_configured": true}
	})
	s.route("POST /api/v1/admin/plugins", true, func(q *request) any {
		m := q.body()
		textField(m, "id", 1, 110, true)
		textField(m, "label", 1, 255, true)
		id := str(m, "id")
		if !sourceID.MatchString(id) {
			fail(422, "Invalid plugin ID")
		}
		permissions := pluginPermissions(m["permissions"])
		source := q.pluginSource(id, clean(str(m, "label")), "")
		secret := pluginSecret()
		encrypted := must(s.Config.Encrypt(secret))
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions)
			VALUES($1,$2,$3,$4)`, id, source, encrypted, must(json.Marshal(permissions)))
		q.w.Header().Set("Cache-Control", "no-store")
		q.status = 201
		return M{"id": id, "source_id": source, "permissions": permissions, "secret": secret, "enabled": true}
	})
	s.route("POST /api/v1/admin/plugins/packages", true, func(q *request) any {
		if q.r.Header.Get("Content-Type") != "application/octet-stream" {
			fail(415, "Expected plugin package")
		}
		if !strings.HasSuffix(strings.ToLower(q.r.Header.Get("X-Plugin-Filename")), ".secretary-plugin") {
			fail(422, "Expected .secretary-plugin file")
		}
		raw, err := io.ReadAll(http.MaxBytesReader(q.w, q.r.Body, maxPluginPackage))
		if err != nil {
			fail(413, "Plugin package is too large")
		}
		manifest, digest, err := inspectPluginPackage(raw)
		if err != nil {
			fail(422, "Invalid plugin package or checksum")
		}
		secret := pluginSecret()
		source := q.pluginSource(manifest.ID, manifest.Label, manifest.AdoptSourceID)
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,package_version,package_sha256,package_manifest,package_bytes)
			VALUES($1,$2,$3,$4,false,$5,$6,$7,$8)`, manifest.ID, source, must(s.Config.Encrypt(secret)),
			must(json.Marshal(manifest.Permissions)), manifest.Version, digest, must(json.Marshal(manifest)), raw)
		q.w.Header().Set("Cache-Control", "no-store")
		q.status = http.StatusCreated
		return M{"id": manifest.ID, "source_id": source, "package_version": manifest.Version,
			"package_sha256": digest, "permissions": manifest.Permissions, "enabled": false, "secret": secret}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/rotate-key", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		secret := pluginSecret()
		q.exec("UPDATE plugin_installations SET secret_encrypted=$2,updated_at=now() WHERE id=$1", id, must(s.Config.Encrypt(secret)))
		q.one("SELECT id FROM plugin_installations WHERE id=$1", id)
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"id": id, "secret": secret}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/disable", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		q.exec("UPDATE plugin_installations SET enabled=false,runtime_state='STOPPED',runtime_error='',updated_at=now() WHERE id=$1", id)
		row := q.one("SELECT "+pluginListColumns+" FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1", id)
		return pluginPublic(row)
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/enable", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		q.exec("UPDATE plugin_installations SET enabled=true,updated_at=now() WHERE id=$1", id)
		row := q.one("SELECT "+pluginListColumns+" FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1", id)
		return pluginPublic(row)
	})
	s.route("DELETE /api/v1/admin/plugins/{plugin}", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		row := q.one("SELECT source_id FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		q.exec("DELETE FROM plugin_installations WHERE id=$1", id)
		q.exec("UPDATE communication_sources SET enabled=false,configuration_deleted=true,updated_at=now() WHERE id=$1 AND source_type='plugin'", row["source_id"])
		_ = os.Remove(s.pluginSettingsPath(id))
		q.status = http.StatusNoContent
		return nil
	})
	s.route("POST /api/v1/plugins/{plugin}/conversations:batch", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginConversationWrite)
		var body M
		decoder := json.NewDecoder(bytes.NewReader(raw))
		if decoder.Decode(&body) != nil || body == nil {
			fail(422, "Expected JSON object")
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			fail(422, "Invalid JSON body")
		}
		if contracts.ValidateRequest(q.r.Pattern, body) != nil {
			fail(422, "Request does not match the API schema")
		}
		items, ok := body["messages"].([]any)
		if !ok || len(items) > 100 {
			fail(422, "Invalid messages batch")
		}
		source := str(plugin, "source_id")
		seen := map[string]bool{}
		result := M{"source_id": source, "created": 0, "updated": 0, "unchanged": 0}
		for _, value := range items {
			message, ok := value.(map[string]any)
			if !ok {
				fail(422, "Invalid message")
			}
			m := M(message)
			textField(m, "external_id", 1, 512, true)
			textField(m, "thread_external_id", 1, 512, true)
			textField(m, "body", 1, 8<<20, true)
			dateField(m, "occurred_at", true)
			for key, limit := range map[string]int{"subject": 2000, "author": 512, "source_url": 4000} {
				textField(m, key, 0, limit, false)
			}
			enum(m, "direction", "INCOMING", "OUTGOING", "INTERNAL")
			if seen[str(m, "external_id")] {
				fail(422, "Duplicate external_id in batch")
			}
			seen[str(m, "external_id")] = true
			participants := m["participants"]
			if participants == nil {
				participants = []any{}
			}
			if _, ok := participants.([]any); !ok {
				fail(422, "Invalid participants")
			}
			direction := str(m, "direction")
			if direction == "" {
				direction = "INCOMING"
			}
			event := M{"source_id": source, "source_type": "plugin", "external_id": m["external_id"],
				"event_type": "message", "thread_external_id": m["thread_external_id"], "direction": direction,
				"subject": m["subject"], "author": m["author"], "participants": participants,
				"occurred_at": m["occurred_at"], "body": m["body"], "source_url": m["source_url"]}
			event["content_hash"] = hash(event)
			old := q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2 FOR UPDATE", source, m["external_id"])
			if len(old) == 0 {
				row := q.insert("communication_events", event)
				q.rebuildThread(row, M{})
				result["created"] = result["created"].(int) + 1
			} else if str(old[0], "content_hash") == str(event, "content_hash") {
				result["unchanged"] = result["unchanged"].(int) + 1
			} else {
				if old[0]["event_type"] != "message" {
					fail(409, "External ID belongs to another event")
				}
				previousThread := str(old[0], "thread_external_id")
				event["analysis_state"] = "PENDING"
				event["analysis_error"] = nil
				event["analysis_result"] = M{}
				event["analyzed_at"] = nil
				event["next_analysis_at"] = nil
				row := q.update("communication_events", old[0]["id"], event)
				if previousThread != str(row, "thread_external_id") {
					q.rebuildThread(old[0], M{})
				}
				q.rebuildThread(row, M{})
				result["updated"] = result["updated"].(int) + 1
			}
		}
		q.status = http.StatusAccepted
		return result
	})
}
