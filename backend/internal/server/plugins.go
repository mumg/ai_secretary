package server

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
	"github.com/mumg/ai_secretary/backend/internal/safelog"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

const pluginConversationWrite = "conversations.write"
const pluginTaskWrite = "tasks.write"
const pluginMeetingWrite = "meetings.write"
const pluginResourceRead = "resources.read"
const pluginLLMAnalyze = "llm.analyze"
const pluginDocumentExtract = "documents.extract"

var pluginNonce = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var pluginMetricName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

func pluginSecret() string {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(key[:])
}

func newerPluginVersion(next, current string) bool {
	a, b := strings.Split(next, "."), strings.Split(current, ".")
	if len(a) != 3 || len(b) != 3 {
		return false
	}
	for i := range a {
		left, right := strings.TrimLeft(a[i], "0"), strings.TrimLeft(b[i], "0")
		if len(left) != len(right) {
			return len(left) > len(right)
		}
		if left != right {
			return left > right
		}
	}
	return false
}

// A code-only upgrade may keep configured sources running. Changes to the
// configuration flow, resource ownership or granted permissions need review.
func pluginConfigurationUnchanged(current, next M, currentPermissions, nextPermissions any) bool {
	if !samePluginConfigurationValue(currentPermissions, nextPermissions) {
		return false
	}
	for _, key := range []string{"settings_fields", "configuration_steps", "auth_flows", "resource_rules"} {
		if !samePluginConfigurationValue(current[key], next[key]) {
			return false
		}
	}
	return true
}

func samePluginConfigurationValue(current, next any) bool {
	var left, right any
	check(json.Unmarshal(must(json.Marshal(current)), &left))
	check(json.Unmarshal(must(json.Marshal(next)), &right))
	return reflect.DeepEqual(left, right)
}

func pluginPermissions(value any) []string {
	items, ok := value.([]any)
	if !ok || len(items) == 0 || len(items) > 6 {
		fail(422, "Invalid plugin permissions")
	}
	seen := map[string]bool{}
	permissions := []string{}
	for _, item := range items {
		permission, ok := item.(string)
		if !ok || (permission != pluginConversationWrite && permission != pluginTaskWrite && permission != pluginMeetingWrite && permission != "auth.interactive" && permission != pluginResourceRead && permission != pluginLLMAnalyze && permission != pluginDocumentExtract) || seen[permission] {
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
		"runtime_state": row["runtime_state"], "runtime_error": row["runtime_error"],
		"configuration_complete": row["configuration_completed_at"] != nil,
		"package_id":             row["package_id"], "capability_id": row["capability_id"], "is_template": row["is_template"]}
	steps, _ := obj(row, "package_manifest")["configuration_steps"].([]any)
	if steps == nil {
		steps = []any{}
	}
	public["configuration_steps"] = steps
	public["settings_fields"] = obj(row, "package_manifest")["settings_fields"]
	public["auth_flows"] = obj(row, "package_manifest")["auth_flows"]
	public["resource_rules"] = obj(row, "package_manifest")["resource_rules"]
	public["source_capabilities"] = obj(row, "package_manifest")["source_capabilities"]
	if str(obj(row, "package_manifest"), "icon") != "" {
		public["icon_url"] = "/api/v1/admin/plugin-icons/" + str(row, "id")
	}
	return public
}

const pluginListColumns = "p.id,p.source_id,p.secret_encrypted,p.permissions,p.enabled,p.created_at,p.package_version,p.package_sha256,p.package_manifest,p.runtime_state,p.runtime_error,p.package_id,p.capability_id,p.is_template,p.configuration_completed_at,s.label"

func (s *Server) pluginSettingsPath(id string) string {
	return filepath.Join(s.Config.DataDir, "plugin-configs", id+".json")
}

func (s *Server) pluginSettingsConfigured(id string, fields []any) bool {
	content, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil {
		return false
	}
	var settings map[string]string
	if json.Unmarshal(content, &settings) != nil {
		return false
	}
	for _, raw := range fields {
		field, ok := raw.(map[string]any)
		if ok && pluginSettingApplies(M(field), settings) && boolean(M(field), "required") && strings.TrimSpace(settings[str(M(field), "id")]) == "" {
			return false
		}
	}
	return true
}

// Return only values that are safe to display in the admin editor. Secret and
// hidden fields are represented by their names so the editor can show that a
// value exists without sending it back to the browser.
func (s *Server) pluginSettingsView(id string, fields []any) (M, []string) {
	values := M{}
	configured := []string{}
	content, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil {
		return values, configured
	}
	settings := map[string]string{}
	if json.Unmarshal(content, &settings) != nil {
		return values, configured
	}
	for _, raw := range fields {
		field, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		definition := M(field)
		name := str(definition, "id")
		value := settings[name]
		if value == "" {
			continue
		}
		if boolean(definition, "secret") || boolean(definition, "hidden") {
			configured = append(configured, name)
		} else {
			values[name] = value
		}
	}
	return values, configured
}

func (s *Server) pluginAuthConfigured(id string, flows []any) bool {
	var settings map[string]string
	content, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil || json.Unmarshal(content, &settings) != nil {
		return false
	}
	for _, raw := range flows {
		flow, ok := raw.(map[string]any)
		if ok && pluginSettingApplies(M(flow), settings) && (settings[str(M(flow), "credential_field")] != "" ||
			settings[str(M(flow), "cookie_field")] != "") {
			complete := true
			if extras, ok := flow["extra_credential_fields"].([]any); ok {
				for _, extra := range extras {
					complete = complete && settings[extra.(string)] != ""
				}
			}
			if complete {
				return true
			}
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
			q.exec("UPDATE communication_sources SET enabled=true,configuration_deleted=false,updated_at=now() WHERE id=$1", adopt)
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
		!((permission == "" || permission == pluginTaskWrite || permission == pluginResourceRead) && str(source, "source_type") == "external_tasks")) {
		fail(403, "Plugin source is disabled")
	}
	allowed := false
	for _, p := range stringsArray(plugin["permissions"]) {
		allowed = allowed || p == permission
	}
	if permission != "" && !allowed {
		fail(403, "Plugin permission denied")
	}
	limit := int64(8 << 20)
	if permission == pluginMeetingWrite || permission == pluginDocumentExtract {
		limit = 32 << 20
	}
	raw, err := io.ReadAll(http.MaxBytesReader(q.w, q.r.Body, limit))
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
	s.pluginMeetingRoutes()
	s.pluginTaskStateRoutes()
	s.pluginDocumentRoutes()
	s.pluginContextRoutes()
	s.pluginLLMRoutes()
	s.pluginConfigurationRoutes()
	s.route("POST /api/v1/plugins/{plugin}/status", true, func(q *request) any {
		plugin, raw := q.signedPlugin("")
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
		if rawMetrics, ok := body["metrics"]; ok {
			metrics, valid := rawMetrics.(map[string]any)
			if !valid || len(metrics) > 24 {
				fail(422, "Invalid plugin metrics")
			}
			for key, value := range metrics {
				number, ok := value.(float64)
				if !pluginMetricName.MatchString(key) || !ok || number < 0 || number > 1e12 || strings.HasPrefix(key, "source_") {
					fail(422, "Invalid plugin metrics")
				}
			}
		}
		source := q.one("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", plugin["source_id"])
		reportedStatus := str(body, "status")
		switch reportedStatus {
		case "OK":
			q.update("communication_sources", plugin["source_id"], M{"last_error": nil, "sync_failure_count": 0})
		case "DEGRADED", "ERROR":
			failures := int(num(source, "sync_failure_count")) + 1
			var visibleMessage any
			if failures < 3 {
				body["status"] = "UNKNOWN"
				if source["last_sync_at"] != nil {
					body["status"] = "OK"
				}
				body["message"] = nil
			} else {
				visibleMessage = body["message"]
			}
			q.update("communication_sources", plugin["source_id"], M{"last_error": visibleMessage, "sync_failure_count": failures})
		}
		body["label"] = plugin["label"]
		body["component_type"] = "external_loader"
		interval := int(num(obj(source, "settings"), "poll_interval_seconds"))
		body["ttl_seconds"] = min(86400, max(900, interval*3))
		// A signed status report proves that the plugin process is running.
		q.exec("UPDATE plugin_installations SET runtime_state='RUNNING',runtime_error='',runtime_updated_at=now() WHERE id=$1", plugin["id"])
		// Each source reports OK only after its own successful synchronization.
		if !boolean(plugin, "is_template") && reportedStatus == "OK" {
			q.update("communication_sources", plugin["source_id"], M{"last_sync_at": time.Now().UTC(), "last_error": nil})
		}
		slog.Info("plugin status reported", "_plugin_event", true,
			"_plugin_kind", safelog.PluginKind(str(plugin, "package_id")), "reported_status", reportedStatus, "status", str(body, "status"))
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
	s.route("POST /api/v1/plugins/{plugin}/tasks:delete", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginTaskWrite)
		var body struct {
			ExternalIDs []string `json:"external_ids"`
		}
		if json.Unmarshal(raw, &body) != nil || len(body.ExternalIDs) == 0 || len(body.ExternalIDs) > 500 {
			fail(422, "Invalid task deletion request")
		}
		seen := map[string]bool{}
		var deleted int64
		for _, external := range body.ExternalIDs {
			if len(external) == 0 || len(external) > 512 || seen[external] {
				fail(422, "Invalid external_id")
			}
			seen[external] = true
			command, err := q.db.Exec(q.Context, `DELETE FROM communication_events WHERE source_id=$1 AND event_type='external_task' AND external_id=$2`, plugin["source_id"], external)
			check(err)
			deleted += command.RowsAffected()
		}
		if deleted > 0 {
			q.rebuildPlan()
		}
		return M{"deleted": deleted}
	})
	s.route("GET /api/v1/admin/plugins", false, func(q *request) any {
		items := []M{}
		for _, row := range q.rows(`SELECT ` + pluginListColumns + ` FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id ORDER BY p.id`) {
			item := pluginPublic(row)
			fields, _ := item["settings_fields"].([]any)
			item["settings_configured"] = s.pluginSettingsConfigured(str(row, "id"), fields)
			item["settings_values"], item["configured_fields"] = s.pluginSettingsView(str(row, "id"), fields)
			if flows, ok := item["auth_flows"].([]any); ok && len(flows) > 0 {
				item["auth_configured"] = s.pluginAuthConfigured(str(row, "id"), flows)
				resolved := []M{}
				for _, raw := range flows {
					flow := M(raw.(map[string]any))
					settings := map[string]string{}
					for key, value := range obj(item, "settings_values") {
						settings[key], _ = value.(string)
					}
					if !pluginSettingApplies(flow, settings) {
						continue
					}
					if str(flow, "start_url_setting") != "" {
						base, valid := pluginHTTPS(str(obj(item, "settings_values"), str(flow, "start_url_setting")))
						if !valid || base.RawQuery != "" {
							continue
						}
						base.Path = strings.TrimRight(base.Path, "/")
						clone := M{}
						for key, value := range flow {
							clone[key] = value
						}
						clone["start_url"] = base.String()
						clone["capture"] = M{"kind": str(obj(flow, "capture"), "kind"), "origin": base.Scheme + "://" + base.Host}
						clone["verification"] = M{"url": base.String() + str(flow, "verify_path")}
						flow = clone
					}
					resolved = append(resolved, flow)
				}
				item["auth_flows"] = resolved
			}
			items = append(items, item)
		}
		return M{"items": items}
	})
	s.mux.HandleFunc("GET /api/v1/admin/plugin-icons/{plugin}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		var raw []byte
		var name string
		err := s.Pool.QueryRow(r.Context(), `SELECT package_bytes,coalesce(package_manifest->>'icon','')
			FROM plugin_installations WHERE id=$1`, id).Scan(&raw, &name)
		if err != nil || name == "" {
			http.NotFound(w, r)
			return
		}
		archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		for _, file := range archive.File {
			if file.Name != name || file.UncompressedSize64 > 512<<10 {
				continue
			}
			reader, openErr := file.Open()
			if openErr != nil {
				break
			}
			content, readErr := io.ReadAll(io.LimitReader(reader, (512<<10)+1))
			_ = reader.Close()
			if readErr != nil || len(content) > 512<<10 {
				break
			}
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "private, max-age=300")
			_, _ = w.Write(content)
			return
		}
		http.NotFound(w, r)
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/sources", true, func(q *request) any {
		packageID := q.r.PathValue("plugin")
		if !sourceID.MatchString(packageID) {
			fail(404, "Plugin not found")
		}
		root := q.one(`SELECT package_manifest,permissions,enabled,is_template,package_sha256
			FROM plugin_installations WHERE id=$1 FOR UPDATE`, packageID)
		if !boolean(root, "is_template") {
			fail(409, "Plugin source templates are unavailable")
		}
		body := q.body()
		textField(body, "capability_id", 1, 64, true)
		textField(body, "label", 1, 255, true)
		var capability M
		for _, raw := range obj(root, "package_manifest")["source_capabilities"].([]any) {
			item := M(raw.(map[string]any))
			if str(item, "id") == str(body, "capability_id") {
				capability = item
				break
			}
		}
		if capability == nil {
			fail(422, "Unknown source capability")
		}
		clone := M{}
		for key, value := range obj(root, "package_manifest") {
			clone[key] = value
		}
		if _, ok := capability["status_metrics"]; ok {
			clone["status_metrics"] = capability["status_metrics"]
		}
		clone["configuration_steps"] = capability["configuration_steps"]
		clone["settings_fields"] = capability["settings_fields"]
		clone["auth_flows"] = capability["auth_flows"]
		clone["resource_rules"] = capability["resource_rules"]
		clone["delete_imported_data_on_delete"] = capability["delete_imported_data_on_delete"]
		if str(capability, "icon") != "" {
			clone["icon"] = capability["icon"]
		}
		if _, exists := body["resource_rules"]; exists {
			fail(422, "Правила извлечения задаются плагином")
		}
		id := "src_" + strings.ReplaceAll(newID(), "-", "")
		source := q.pluginSource(id, clean(str(body, "label")), "")
		q.exec("UPDATE communication_sources SET enabled=false WHERE id=$1", source)
		secret := must(s.Config.Encrypt(pluginSecret()))
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
			package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id)
			SELECT $1,$2,$3,$4,false,package_version,package_sha256,$5,package_bytes,$6,$7
			FROM plugin_installations WHERE id=$8`, id, source, secret,
			must(json.Marshal(capability["permissions"])), must(json.Marshal(clone)), packageID, body["capability_id"], packageID)
		q.status = http.StatusCreated
		return M{"id": id, "source_id": source, "package_id": packageID, "capability_id": body["capability_id"], "enabled": false}
	})
	s.route("PUT /api/v1/admin/plugins/{plugin}/settings", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		row := q.one("SELECT package_manifest,enabled,configuration_completed_at FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		if row["configuration_completed_at"] != nil {
			fail(409, "Нажмите «Изменить», чтобы заново настроить источник")
		}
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
		for key := range current {
			if !allowed[key] {
				delete(current, key)
			}
		}
		resetSecrets := false
		for _, raw := range fields {
			field := M(raw.(map[string]any))
			key := str(field, "id")
			if next, ok := values[key].(string); ok && next != "" && next != current[key] {
				options, _ := field["options"].([]any)
				resetSecrets = resetSecrets || len(options) > 0
				if rules, ok := obj(row, "package_manifest")["resource_rules"].([]any); ok {
					for _, rule := range rules {
						resetSecrets = resetSecrets || str(M(rule.(map[string]any)), "url_setting") == key
					}
				}
				if flows, ok := obj(row, "package_manifest")["auth_flows"].([]any); ok {
					for _, flow := range flows {
						resetSecrets = resetSecrets || str(M(flow.(map[string]any)), "start_url_setting") == key
					}
				}
			}
		}
		if resetSecrets {
			for _, raw := range fields {
				field := M(raw.(map[string]any))
				if boolean(field, "secret") {
					delete(current, str(field, "id"))
				}
			}
		}
		for key, value := range values {
			setting, valid := value.(string)
			if !allowed[key] || !valid || len(setting) > 65536 {
				fail(422, "Invalid plugin setting")
			}
			for _, raw := range fields {
				field := M(raw.(map[string]any))
				if str(field, "id") == key && ((!validPluginInteger(field, setting)) ||
					boolean(field, "table") && !validPluginSelectionTable(setting, pluginTableMax(field))) {
					fail(422, "Invalid plugin setting")
				}
			}
			if setting != "" {
				if boolean(row, "enabled") && current[key] != setting {
					rules, _ := obj(row, "package_manifest")["resource_rules"].([]any)
					for _, raw := range rules {
						if str(M(raw.(map[string]any)), "url_setting") == key {
							fail(409, "Выключите источник перед сменой его адреса")
						}
					}
				}
				current[key] = setting
			}
		}
		for _, raw := range fields {
			field := M(raw.(map[string]any))
			key := str(field, "id")
			if !pluginSettingApplies(field, current) {
				delete(current, key)
				continue
			}
			options, _ := field["options"].([]any)
			if len(options) > 0 && current[key] != "" {
				found := false
				for _, option := range options {
					found = found || str(M(option.(map[string]any)), "value") == current[key]
				}
				if !found {
					fail(422, "Недопустимый вариант настройки")
				}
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
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,package_id)
			VALUES($1,$2,$3,$4,$1)`, id, source, encrypted, must(json.Marshal(permissions)))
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
		existing := q.rows(`SELECT source_id,secret_encrypted,permissions,enabled,configuration_completed_at,
			package_version,package_manifest,is_template,package_bytes IS NOT NULL AS installed
			FROM plugin_installations WHERE id=$1 FOR UPDATE`, manifest.ID)
		if len(existing) > 0 {
			current := existing[0]
			if boolean(current, "installed") && boolean(current, "is_template") &&
				len(manifest.SourceCapabilities) > 0 && newerPluginVersion(manifest.Version, str(current, "package_version")) {
				instances := q.rows("SELECT id,capability_id,package_manifest,permissions,enabled,configuration_completed_at FROM plugin_installations WHERE package_id=$1 AND id<>$1 FOR UPDATE", manifest.ID)
				reconfigure := []string{}
				for _, instance := range instances {
					var capability *pluginSourceCapability
					for i := range manifest.SourceCapabilities {
						if manifest.SourceCapabilities[i].ID == str(instance, "capability_id") {
							capability = &manifest.SourceCapabilities[i]
							break
						}
					}
					if capability == nil {
						fail(409, "The new package no longer supports an existing source type")
					}
					clone := M{}
					_ = json.Unmarshal(must(json.Marshal(manifest)), &clone)
					inheritMetricDefinitions(clone, capability.StatusMetrics)
					clone["configuration_steps"] = capability.ConfigurationSteps
					clone["settings_fields"] = capability.SettingsFields
					clone["auth_flows"] = capability.AuthFlows
					clone["resource_rules"] = capability.ResourceRules
					clone["delete_imported_data_on_delete"] = capability.DeleteImportedDataOnDelete
					if capability.Icon != "" {
						clone["icon"] = capability.Icon
					}
					compatible := pluginConfigurationUnchanged(obj(instance, "package_manifest"), clone,
						instance["permissions"], capability.Permissions)
					if !compatible {
						q.disableResourceRules(str(instance, "id"))
						if instance["configuration_completed_at"] != nil {
							reconfigure = append(reconfigure, str(instance, "id"))
						}
					}
					enabled := compatible && boolean(instance, "enabled")
					completed := instance["configuration_completed_at"]
					if !compatible {
						completed = nil
					}
					q.exec(`UPDATE plugin_installations SET permissions=$2,enabled=$7,configuration_completed_at=$8,package_version=$3,
						package_sha256=$4,package_manifest=$5,package_bytes=$6,runtime_state='STOPPED',
						runtime_error='',updated_at=now() WHERE id=$1`, instance["id"],
						must(json.Marshal(capability.Permissions)), manifest.Version, digest, must(json.Marshal(clone)), raw, enabled, completed)
					if !compatible {
						q.exec(`UPDATE communication_sources SET enabled=false,updated_at=now()
							WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)`, instance["id"])
					}
				}
				q.exec(`UPDATE plugin_installations SET permissions=$2,enabled=false,configuration_completed_at=NULL,package_version=$3,
					package_sha256=$4,package_manifest=$5,package_bytes=$6,runtime_state='STOPPED',
					runtime_error='',updated_at=now() WHERE id=$1`, manifest.ID,
					must(json.Marshal(manifest.Permissions)), manifest.Version, digest, must(json.Marshal(manifest)), raw)
				check(s.provisionPluginSources(q.Context, q.db, manifest.ID))
				q.status = http.StatusOK
				return M{"id": manifest.ID, "source_id": current["source_id"],
					"package_version": manifest.Version, "package_sha256": digest, "enabled": false,
					"reconfigure_ids": reconfigure}
			}
			if boolean(current, "installed") && !boolean(current, "is_template") &&
				len(manifest.SourceCapabilities) == 1 && len(obj(current, "package_manifest")) > 0 &&
				newerPluginVersion(manifest.Version, str(current, "package_version")) {
				capability := manifest.SourceCapabilities[0]
				legacyFields, _ := obj(current, "package_manifest")["settings_fields"].([]any)
				compatible := len(legacyFields) == len(capability.SettingsFields)
				for _, field := range legacyFields {
					id := str(M(field.(map[string]any)), "id")
					found := false
					for _, next := range capability.SettingsFields {
						found = found || next.ID == id
					}
					compatible = compatible && found
				}
				if compatible {
					instanceID := "src_" + strings.ReplaceAll(newID(), "-", "")
					settings := s.pluginSettingsPath(manifest.ID)
					if saved, readErr := os.ReadFile(settings); readErr == nil {
						if writeErr := os.WriteFile(s.pluginSettingsPath(instanceID), saved, 0600); writeErr != nil {
							fail(500, "Cannot migrate source settings")
						}
					} else if !os.IsNotExist(readErr) {
						fail(500, "Cannot migrate source settings")
					}
					clone := M{}
					_ = json.Unmarshal(must(json.Marshal(manifest)), &clone)
					inheritMetricDefinitions(clone, capability.StatusMetrics)
					clone["configuration_steps"] = capability.ConfigurationSteps
					clone["settings_fields"] = capability.SettingsFields
					clone["auth_flows"] = capability.AuthFlows
					clone["resource_rules"] = capability.ResourceRules
					if capability.Icon != "" {
						clone["icon"] = capability.Icon
					}
					q.disableResourceRules(manifest.ID)
					contextEntries := q.rows("SELECT key,value_cipher,updated_at FROM plugin_context_entries WHERE plugin_id=$1", manifest.ID)
					q.exec("DELETE FROM plugin_installations WHERE id=$1", manifest.ID)
					templateSource := "plugin_tpl_" + strings.ReplaceAll(newID(), "-", "")
					q.exec(`INSERT INTO communication_sources(id,label,source_type,enabled,settings)
						VALUES($1,$2,'plugin',false,'{}')`, templateSource, manifest.Label)
					q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
						package_version,package_sha256,package_manifest,package_bytes,package_id,is_template)
						VALUES($1,$2,$3,$4,false,$5,$6,$7,$8,$1,true)`, manifest.ID, templateSource,
						must(s.Config.Encrypt(pluginSecret())), must(json.Marshal(manifest.Permissions)), manifest.Version,
						digest, must(json.Marshal(manifest)), raw)
					q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
						package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id)
						VALUES($1,$2,$3,$4,false,$5,$6,$7,$8,$9,$10)`, instanceID, current["source_id"],
						current["secret_encrypted"], must(json.Marshal(capability.Permissions)), manifest.Version,
						digest, must(json.Marshal(clone)), raw, manifest.ID, capability.ID)
					for _, entry := range contextEntries {
						q.exec("INSERT INTO plugin_context_entries(plugin_id,key,value_cipher,updated_at) VALUES($1,$2,$3,$4)",
							instanceID, entry["key"], entry["value_cipher"], entry["updated_at"])
					}
					q.exec("UPDATE communication_sources SET enabled=false,configuration_deleted=false,updated_at=now() WHERE id=$1", current["source_id"])
					q.status = http.StatusOK
					return M{"id": manifest.ID, "source_id": current["source_id"], "instance_id": instanceID,
						"package_version": manifest.Version, "package_sha256": digest, "enabled": false,
						"reconfigure_ids": []string{instanceID}}
				}
			}
			if !boolean(current, "installed") || boolean(current, "is_template") ||
				len(manifest.SourceCapabilities) > 0 ||
				!newerPluginVersion(manifest.Version, str(current, "package_version")) ||
				str(obj(current, "package_manifest"), "adopt_source_id") != manifest.AdoptSourceID {
				fail(409, "A newer compatible plugin package is required")
			}
			compatible := pluginConfigurationUnchanged(obj(current, "package_manifest"),
				M{"settings_fields": manifest.SettingsFields, "configuration_steps": manifest.ConfigurationSteps,
					"auth_flows": manifest.AuthFlows, "resource_rules": manifest.ResourceRules},
				current["permissions"], manifest.Permissions)
			if !compatible {
				q.disableResourceRules(manifest.ID)
			}
			enabled := compatible && boolean(current, "enabled")
			completed := current["configuration_completed_at"]
			if !compatible {
				completed = nil
			}
			q.exec(`UPDATE plugin_installations SET permissions=$2,enabled=$7,configuration_completed_at=$8,package_version=$3,
				package_sha256=$4,package_manifest=$5,package_bytes=$6,runtime_state='STOPPED',
				runtime_error='',updated_at=now() WHERE id=$1`, manifest.ID,
				must(json.Marshal(manifest.Permissions)), manifest.Version, digest, must(json.Marshal(manifest)), raw, enabled, completed)
			q.exec("UPDATE communication_sources SET label=$2,updated_at=now() WHERE id=$1",
				current["source_id"], manifest.Label)
			if !compatible {
				q.exec("UPDATE communication_sources SET enabled=false,updated_at=now() WHERE id=$1", current["source_id"])
			}
			reconfigure := []string{}
			if !compatible && current["configuration_completed_at"] != nil {
				reconfigure = append(reconfigure, manifest.ID)
			}
			q.status = http.StatusOK
			return M{"id": manifest.ID, "source_id": current["source_id"],
				"package_version": manifest.Version, "package_sha256": digest, "enabled": enabled,
				"reconfigure_ids": reconfigure}
		}
		secret := pluginSecret()
		source := q.pluginSource(manifest.ID, manifest.Label, manifest.AdoptSourceID)
		template := len(manifest.SourceCapabilities) > 0
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,package_version,package_sha256,package_manifest,package_bytes,package_id,is_template)
			VALUES($1,$2,$3,$4,false,$5,$6,$7,$8,$1,$9)`, manifest.ID, source, must(s.Config.Encrypt(secret)),
			must(json.Marshal(manifest.Permissions)), manifest.Version, digest, must(json.Marshal(manifest)), raw, template)
		if template {
			q.exec("UPDATE communication_sources SET enabled=false WHERE id=$1", source)
			if manifest.ID == "mts_link_meetings" {
				q.migrateMTSLinkSources(manifest, raw, digest)
			}
			check(s.provisionPluginSources(q.Context, q.db, manifest.ID))
		}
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
		q.exec(`UPDATE communication_sources SET enabled=false,updated_at=now()
			WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1 AND capability_id IS NOT NULL)`, id)
		q.disableResourceRules(id)
		row := q.one("SELECT "+pluginListColumns+" FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1", id)
		return pluginPublic(row)
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/enable", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		plugin := q.one("SELECT package_manifest,configuration_completed_at FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		if steps, _ := obj(plugin, "package_manifest")["configuration_steps"].([]any); len(steps) > 0 && plugin["configuration_completed_at"] == nil {
			fail(409, "Завершите мастер настройки источника")
		}
		replace := false
		if q.r.ContentLength > 0 {
			body := q.body()
			replace = boolean(body, "replace_conflicting_rules")
		}
		if conflicts := q.activateResourceRules(id, obj(plugin, "package_manifest"), replace); len(conflicts) > 0 {
			labels := []string{}
			for _, conflict := range conflicts {
				labels = append(labels, str(conflict, "plugin_id")+": "+str(conflict, "prefix"))
			}
			fail(409, "Конфликт правил ресурсов: "+strings.Join(labels, ", ")+". Подтвердите передачу этих правил новому плагину.")
		}
		q.exec("UPDATE plugin_installations SET enabled=true,updated_at=now() WHERE id=$1", id)
		q.exec(`UPDATE communication_sources SET enabled=true,updated_at=now()
			WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1 AND capability_id IS NOT NULL)`, id)
		row := q.one("SELECT "+pluginListColumns+" FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1", id)
		return pluginPublic(row)
	})
	s.route("DELETE /api/v1/admin/plugins/{plugin}", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		row := q.one("SELECT id,is_template FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		instances := []M{row}
		if boolean(row, "is_template") {
			instances = q.rows("SELECT id FROM plugin_installations WHERE package_id=$1 ORDER BY is_template,id FOR UPDATE", id)
		}
		for _, instance := range instances {
			instanceID := str(instance, "id")
			q.disableResourceRules(instanceID)
			data := q.one("SELECT source_id,package_manifest FROM plugin_installations WHERE id=$1", instanceID)
			if boolean(obj(data, "package_manifest"), "delete_imported_data_on_delete") {
				q.exec("DELETE FROM communication_events WHERE source_id=$1", data["source_id"])
			}
			q.exec(`UPDATE communication_sources SET enabled=false,configuration_deleted=true,updated_at=now()
				WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)`, instanceID)
			q.exec("DELETE FROM component_statuses WHERE id=$1", "plugin-"+instanceID)
			q.exec("DELETE FROM plugin_installations WHERE id=$1", instanceID)
			_ = os.Remove(s.pluginSettingsPath(instanceID))
		}
		q.exec("DELETE FROM daily_plans")
		q.status = http.StatusNoContent
		return nil
	})
	s.route("POST /api/v1/plugins/{plugin}/resource-jobs:claim", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginResourceRead)
		if len(raw) > 2 && string(raw) != "null" {
			fail(422, "Invalid resource claim request")
		}
		return M{"jobs": q.claimResourceJobs(str(plugin, "id"))}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/resources:search", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		if !sourceID.MatchString(id) {
			fail(404, "Plugin not found")
		}
		body := q.body()
		textField(body, "query", 2, 500, true)
		row := q.one(`SELECT p.enabled,coalesce(bool_or(r.active AND r.operations ? 'search'),false) AS can_search
			FROM plugin_installations p LEFT JOIN plugin_resource_rules r ON r.plugin_id=p.id
			WHERE p.id=$1 GROUP BY p.id`, id)
		if !boolean(row, "enabled") || !boolean(row, "can_search") {
			fail(409, "Plugin search is unavailable")
		}
		searchID := newID()
		q.exec(`INSERT INTO plugin_resource_searches(id,plugin_id,query) VALUES($1,$2,$3)`, searchID, id, body["query"])
		q.status = http.StatusAccepted
		return M{"id": searchID, "state": "PENDING"}
	})
	s.route("GET /api/v1/admin/plugins/resource-searches/{id}", false, func(q *request) any {
		row := q.one(`SELECT id,plugin_id,query,state,results,detail,created_at,updated_at
			FROM plugin_resource_searches WHERE id=$1`, q.id("id"))
		return row
	})
	s.route("POST /api/v1/plugins/{plugin}/resource-jobs:complete", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginResourceRead)
		var body M
		if json.Unmarshal(raw, &body) != nil || body == nil {
			fail(422, "Invalid resource completion")
		}
		return q.completeResourceJob(str(plugin, "id"), body)
	})
	s.route("POST /api/v1/plugins/{plugin}/resource-availability", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginResourceRead)
		var body M
		if json.Unmarshal(raw, &body) != nil || body == nil || body["available"] != true {
			fail(422, "Expected available=true")
		}
		return M{"requeued": q.resourceAvailabilityChanged(str(plugin, "id"))}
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

// Move existing MTS Link sources in place. Their source IDs and imported event
// IDs stay intact, so replays cannot duplicate meetings or discard analysis.
func (q *request) migrateMTSLinkSources(manifest pluginManifest, raw []byte, digest string) {
	if len(manifest.SourceCapabilities) != 1 {
		fail(500, "Invalid MTS Link plugin capability")
	}
	capability := manifest.SourceCapabilities[0]
	for _, candidate := range q.rows("SELECT * FROM communication_sources WHERE source_type='mts_link' AND NOT configuration_deleted ORDER BY id") {
		source := q.one("SELECT * FROM communication_sources WHERE id=$1 FOR UPDATE", candidate["id"])
		access, refresh := q.sourceTokens(source)
		if access == "" {
			continue
		}
		id := "src_" + strings.ReplaceAll(newID(), "-", "")
		settings := obj(source, "settings")
		interval := int(num(settings, "poll_interval_seconds"))
		if interval < 10 {
			interval = 900
		}
		days := int(num(obj(q.settings(), "communication_sources"), "initial_sync_days"))
		if days < 1 {
			days = 90
		}
		values := map[string]string{"base_url": str(settings, "base_url"), "access_token": access,
			"refresh_token": refresh, "poll_interval_seconds": strconv.Itoa(interval), "initial_sync_days": strconv.Itoa(days)}
		if err := os.MkdirAll(filepath.Dir(q.server.pluginSettingsPath(id)), 0700); err != nil {
			fail(500, "Cannot migrate MTS Link plugin settings")
		}
		if err := os.WriteFile(q.server.pluginSettingsPath(id), must(json.Marshal(values)), 0600); err != nil {
			fail(500, "Cannot migrate MTS Link plugin settings")
		}
		clone := M{}
		_ = json.Unmarshal(must(json.Marshal(manifest)), &clone)
		inheritMetricDefinitions(clone, capability.StatusMetrics)
		clone["configuration_steps"] = capability.ConfigurationSteps
		clone["settings_fields"] = capability.SettingsFields
		clone["auth_flows"] = capability.AuthFlows
		clone["resource_rules"] = capability.ResourceRules
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
			configuration_completed_at,package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id)
			VALUES($1,$2,$3,$4,$5,now(),$6,$7,$8,$9,$10,$11)`, id, source["id"],
			must(q.server.Config.Encrypt(pluginSecret())), must(json.Marshal(capability.Permissions)),
			boolean(source, "enabled"), manifest.Version, digest, must(json.Marshal(clone)), raw, manifest.ID, capability.ID)
		q.exec("UPDATE communication_sources SET source_type='plugin',credential_encrypted=NULL,updated_at=now() WHERE id=$1", source["id"])
		q.exec("DELETE FROM component_statuses WHERE id=$1", "source-"+str(source, "id"))
	}
}
