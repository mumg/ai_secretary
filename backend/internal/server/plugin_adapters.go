package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

// Explicit scope is the public contract. Known legacy connection fields are
// classified here so old packages can migrate without being rebuilt first.
func adapterField(field M) bool {
	if scope := str(field, "scope"); scope != "" {
		return scope == "adapter"
	}
	if boolean(field, "secret") {
		return true
	}
	switch str(field, "id") {
	case "base_url", "url", "server_url", "auth_type", "api_email", "username", "password", "api_token", "personal_token", "access_token", "refresh_token", "cookie", "cookies", "tenant_id", "client_id", "proxy_url", "request_timeout_seconds", "tls_verify":
		return true
	}
	return false
}

func adapterAddressField(manifest M, key string) bool {
	if key == "base_url" || key == "url" || key == "server_url" {
		return true
	}
	for _, raw := range array(manifest["resource_rules"]) {
		if str(M(raw.(map[string]any)), "url_setting") == key {
			return true
		}
	}
	for _, raw := range array(manifest["auth_flows"]) {
		if str(M(raw.(map[string]any)), "start_url_setting") == key {
			return true
		}
	}
	return false
}

func pluginEditableManifest(row M) M {
	manifest := obj(row, "package_manifest")
	if !boolean(row, "is_adapter") && str(row, "adapter_id") == "" {
		return manifest
	}
	result := M{}
	for k, v := range manifest {
		result[k] = v
	}
	fields := []any{}
	allowed := map[string]bool{}
	for _, raw := range array(manifest["settings_fields"]) {
		f := M(raw.(map[string]any))
		if adapterField(f) == boolean(row, "is_adapter") {
			fields = append(fields, raw)
			allowed[str(f, "id")] = true
		}
	}
	steps := []any{}
	for _, raw := range array(manifest["configuration_steps"]) {
		step := M{}
		for k, v := range raw.(map[string]any) {
			step[k] = v
		}
		ids := []string{}
		for _, id := range stringsArray(step["fields"]) {
			if allowed[id] {
				ids = append(ids, id)
			}
		}
		step["fields"] = ids
		if !boolean(row, "is_adapter") {
			delete(step, "auth_flow")
		}
		if len(ids) > 0 || str(step, "auth_flow") != "" {
			steps = append(steps, map[string]any(step))
		}
	}
	if !boolean(row, "is_adapter") {
		result["auth_flows"] = []any{}
	}
	result["settings_fields"] = fields
	result["configuration_steps"] = steps
	return result
}

func array(value any) []any { items, _ := value.([]any); return items }

func readPluginConfig(path string) (map[string]string, error) {
	values := map[string]string{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(data, &values)
	return values, err
}

func writePluginConfig(path string, values map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if _, err = f.Write(must(json.Marshal(values))); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Idempotent file migration: the adapter is written before credentials are
// removed from a source. Existing adapter values win on crash recovery.
func (s *Server) migrateAdapterSettings(ctx context.Context, db store.DB) error {
	if _, err := db.Exec(ctx, "SELECT pg_advisory_xact_lock(74692031)"); err != nil {
		return err
	}
	rows, err := store.Rows(ctx, db, `SELECT id,adapter_id,package_manifest FROM plugin_installations WHERE adapter_id IS NOT NULL AND NOT adapter_settings_migrated FOR UPDATE`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		source, err := readPluginConfig(s.pluginSettingsPath(str(r, "id")))
		if err != nil {
			return err
		}
		adapter, err := readPluginConfig(s.pluginSettingsPath(str(r, "adapter_id")))
		if err != nil {
			return err
		}
		for _, raw := range array(obj(r, "package_manifest")["settings_fields"]) {
			f := M(raw.(map[string]any))
			key := str(f, "id")
			if adapterField(f) {
				if _, exists := adapter[key]; !exists {
					if value, ok := source[key]; ok {
						adapter[key] = value
					}
				}
				delete(source, key)
			}
		}
		if err = writePluginConfig(s.pluginSettingsPath(str(r, "adapter_id")), adapter); err != nil {
			return err
		}
		if err = writePluginConfig(s.pluginSettingsPath(str(r, "id")), source); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `UPDATE plugin_installations SET adapter_settings_migrated=true WHERE id=$1`, r["id"]); err != nil {
			return err
		}
	}
	return s.migrateDirectConnections(ctx, db)
}

func (s *Server) effectivePluginSettings(ctx context.Context, db store.DB, id string) (map[string]string, error) {
	values, err := readPluginConfig(s.pluginSettingsPath(id))
	if err != nil {
		return nil, err
	}
	rows, err := store.Rows(ctx, db, `SELECT adapter_id FROM plugin_installations WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 && str(rows[0], "adapter_id") != "" {
		parent, err := readPluginConfig(s.pluginSettingsPath(str(rows[0], "adapter_id")))
		if err != nil {
			return nil, err
		}
		for key, value := range parent {
			values[key] = value
		}
	}
	return values, nil
}

func (q *request) pluginAdapterReady(id string) {
	rows := q.rows(`SELECT a.enabled,a.configuration_completed_at FROM plugin_installations p JOIN plugin_installations a ON a.id=p.adapter_id WHERE p.id=$1`, id)
	if len(rows) > 0 && (!boolean(rows[0], "enabled") || rows[0]["configuration_completed_at"] == nil) {
		fail(409, "Настройте и включите подключение источника")
	}
}

// A declared connection type can serve several source capabilities of one package.
// Packages without it retain their existing per-capability compatibility.
func pluginAdapterType(manifest M, capabilityID string) string {
	if value := str(manifest, "adapter_type"); value != "" {
		return "type:" + value
	}
	return "capability:" + capabilityID
}

func (s *Server) pluginAdapterRoutes() {
	s.route("PUT /api/v1/admin/plugins/{plugin}/projects", true, func(q *request) any {
		p := q.one("SELECT source_id FROM plugin_installations WHERE id=$1 AND NOT is_template AND NOT is_adapter", q.r.PathValue("plugin"))
		q.tags(str(p, "source_id"), q.body()["tag_ids"])
		return M{"saved": true}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/adapters", true, func(q *request) any {
		root := q.one(`SELECT * FROM plugin_installations WHERE id=$1 AND is_template FOR UPDATE`, q.r.PathValue("plugin"))
		b := q.body()
		textField(b, "label", 1, 255, true)
		textField(b, "capability_id", 1, 64, true)
		var capability M
		for _, raw := range array(obj(root, "package_manifest")["source_capabilities"]) {
			c := M(raw.(map[string]any))
			if str(c, "id") == str(b, "capability_id") {
				capability = c
			}
		}
		if boolean(capability, "direct_connection") {
			fail(422, "This source connects directly without an adapter")
		}
		if capability == nil {
			fail(422, "Unknown adapter capability")
		}
		id := "adp_" + strings.ReplaceAll(newID(), "-", "")
		source := q.pluginSource(id, clean(str(b, "label")), "")
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id,is_adapter)
   SELECT $1,$2,$3,$4,false,package_version,package_sha256,$5,package_bytes,id,$6,true FROM plugin_installations WHERE id=$7`,
			id, source, must(s.Config.Encrypt(pluginSecret())), must(json.Marshal(capability["permissions"])), must(json.Marshal(sourcePluginManifest(obj(root, "package_manifest"), capability))), b["capability_id"], root["id"])
		q.status = 201
		return M{"id": id, "is_adapter": true}
	})
}

// Legacy packages may use non-string configuration values. Preserve their
// configuration byte-for-byte; only split adapter/source settings are merged.
func (s *Server) runtimePluginConfig(ctx context.Context, db store.DB, id string) ([]byte, error) {
	rows, err := store.Rows(ctx, db, "SELECT adapter_id FROM plugin_installations WHERE id=$1", id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || str(rows[0], "adapter_id") == "" {
		raw, err := os.ReadFile(s.pluginSettingsPath(id))
		if os.IsNotExist(err) {
			return []byte("{}"), nil
		}
		return raw, err
	}
	values, err := s.effectivePluginSettings(ctx, db, id)
	if err != nil {
		return nil, err
	}
	return json.Marshal(values)
}

// Restore direct connections after a package opts out of separate adapters.
// Write merged credentials before detaching sources so retries remain safe.
func (s *Server) migrateDirectConnections(ctx context.Context, db store.DB) error {
	adapters, err := store.Rows(ctx, db, `SELECT id,source_id FROM plugin_installations WHERE is_adapter AND package_manifest->>'direct_connection'='true' FOR UPDATE`)
	if err != nil {
		return err
	}
	for _, adapter := range adapters {
		sources, err := store.Rows(ctx, db, `SELECT id FROM plugin_installations WHERE adapter_id=$1 FOR UPDATE`, adapter["id"])
		if err != nil {
			return err
		}
		if len(sources) == 0 {
			// Keep the same identity and credentials; the full source wizard must now
			// collect polling and channel settings that were absent from the adapter.
			if _, err = db.Exec(ctx, `UPDATE plugin_installations SET is_adapter=false,enabled=false,configuration_completed_at=NULL WHERE id=$1`, adapter["id"]); err != nil {
				return err
			}
			if _, err = db.Exec(ctx, `UPDATE communication_sources SET enabled=false,last_error=NULL,last_verified_at=NULL WHERE id=$1`, adapter["source_id"]); err != nil {
				return err
			}
		} else {
			for _, source := range sources {
				values, err := s.effectivePluginSettings(ctx, db, str(source, "id"))
				if err != nil {
					return err
				}
				if err = writePluginConfig(s.pluginSettingsPath(str(source, "id")), values); err != nil {
					return err
				}
				if _, err = db.Exec(ctx, `UPDATE plugin_installations SET adapter_id=NULL,adapter_settings_migrated=true WHERE id=$1`, source["id"]); err != nil {
					return err
				}
			}
			if _, err = db.Exec(ctx, `DELETE FROM plugin_installations WHERE id=$1`, adapter["id"]); err != nil {
				return err
			}
			if _, err = db.Exec(ctx, `UPDATE communication_sources SET enabled=false,configuration_deleted=true,last_error=NULL WHERE id=$1`, adapter["source_id"]); err != nil {
				return err
			}
		}
		if _, err = db.Exec(ctx, `DELETE FROM component_statuses WHERE id=$1`, "plugin-"+str(adapter, "id")); err != nil {
			return err
		}
	}
	return nil
}
