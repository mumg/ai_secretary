package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

func pluginEditableManifest(row M) M { return obj(row, "package_manifest") }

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

// Legacy credentials are copied into each source before links are detached.
func (s *Server) migrateLegacySourceSettings(ctx context.Context, db store.DB) error {
	if _, err := db.Exec(ctx, "SELECT pg_advisory_xact_lock(74692031)"); err != nil {
		return err
	}
	return s.migrateStandaloneSources(ctx, db)
}

// Compatibility migration only: copy credentials before removing each legacy
// link. Source IDs, imported objects and workflow provider IDs stay unchanged.
func (s *Server) migrateStandaloneSources(ctx context.Context, db store.DB) error {
	rows, err := store.Rows(ctx, db, `SELECT p.id,p.adapter_id,a.enabled AS parent_enabled,a.configuration_completed_at AS parent_completed FROM plugin_installations p JOIN plugin_installations a ON a.id=p.adapter_id FOR UPDATE OF p,a`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		values, err := s.effectivePluginSettings(ctx, db, str(row, "id"))
		if err != nil {
			return err
		}
		if err = writePluginConfig(s.pluginSettingsPath(str(row, "id")), values); err != nil {
			return err
		}
		active := boolean(row, "parent_enabled") && row["parent_completed"] != nil
		if _, err = db.Exec(ctx, `UPDATE plugin_installations SET adapter_id=NULL,adapter_settings_migrated=true,enabled=enabled AND $2 WHERE id=$1`, row["id"], active); err != nil {
			return err
		}
		if !active {
			if _, err = db.Exec(ctx, `UPDATE communication_sources SET enabled=false WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)`, row["id"]); err != nil {
				return err
			}
		}
	}
	// Keep former provider identities as ordinary sources: immutable workflow
	// snapshots can still name them, and their credentials never need copying to a graph.
	if _, err = db.Exec(ctx, `UPDATE communication_sources SET enabled=false WHERE id IN (SELECT source_id FROM plugin_installations WHERE is_adapter AND package_id<>'confluence_resources')`); err != nil {
		return err
	}
	_, err = db.Exec(ctx, `UPDATE plugin_installations SET is_adapter=false,adapter_id=NULL,adapter_settings_migrated=true,enabled=CASE WHEN package_id='confluence_resources' THEN enabled ELSE false END,configuration_completed_at=CASE WHEN package_id='confluence_resources' THEN configuration_completed_at ELSE NULL END WHERE is_adapter`)
	if err != nil {
		return err
	}
	if _, err = db.Exec(ctx, `DELETE FROM component_statuses WHERE component_type='adapter'`); err != nil {
		return err
	}
	return s.migrateConfluenceScopes(ctx, db)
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

func (q *request) pluginSourceReady(id string) {
	rows := q.rows(`SELECT a.enabled,a.configuration_completed_at FROM plugin_installations p JOIN plugin_installations a ON a.id=p.adapter_id WHERE p.id=$1`, id)
	if len(rows) > 0 && (!boolean(rows[0], "enabled") || rows[0]["configuration_completed_at"] == nil) {
		fail(409, "Настройте и включите подключение источника")
	}
}

func (s *Server) pluginSourceProjectRoutes() {
	s.route("PUT /api/v1/admin/plugins/{plugin}/projects", true, func(q *request) any {
		p := q.one("SELECT source_id FROM plugin_installations WHERE id=$1 AND NOT is_template AND NOT is_adapter", q.r.PathValue("plugin"))
		q.tags(str(p, "source_id"), q.body()["tag_ids"])
		return M{"saved": true}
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
