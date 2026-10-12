package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

// A file-backed plugin source waits for its package template. This runs both
// at startup and after a package is installed, so either order is supported.
func (s *Server) provisionPreconfiguredPluginSources(ctx context.Context, packageID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := s.provisionPluginSources(ctx, tx, packageID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) provisionPluginSources(ctx context.Context, db store.DB, packageID string) error {
	for _, source := range s.Config.Preconfiguration.Sources {
		if source.SourceType != "plugin" || packageID != "" && source.PackageID != packageID {
			continue
		}
		if err := s.provisionPluginSource(ctx, db, source); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) provisionPluginSource(ctx context.Context, db store.DB, source config.SourceDefaults) error {
	templates, err := store.Rows(ctx, db, `SELECT package_manifest,package_version,package_sha256,package_bytes
		FROM plugin_installations WHERE id=$1 AND is_template AND package_bytes IS NOT NULL FOR UPDATE`, source.PackageID)
	if err != nil || len(templates) == 0 {
		return err
	}
	template := templates[0]
	var capability M
	for _, raw := range obj(M(template), "package_manifest")["source_capabilities"].([]any) {
		item := M(raw.(map[string]any))
		if str(item, "id") == source.CapabilityID {
			capability = item
			break
		}
	}
	if capability == nil {
		return fmt.Errorf("preconfigured plugin source %s has unknown capability", source.ID)
	}
	manifest := M{}
	for key, value := range obj(M(template), "package_manifest") {
		manifest[key] = value
	}
	for _, key := range []string{"configuration_steps", "settings_fields", "auth_flows", "resource_rules"} {
		manifest[key] = capability[key]
	}
	if icon := str(capability, "icon"); icon != "" {
		manifest["icon"] = icon
	}
	fields, _ := capability["settings_fields"].([]any)
	if err := validatePreconfiguredPluginSettings(source, fields); err != nil {
		return err
	}
	rows, err := store.Rows(ctx, db, "SELECT preconfigured,source_type,credential_encrypted FROM communication_sources WHERE id=$1 FOR UPDATE", source.ID)
	if err != nil {
		return err
	}
	if len(rows) != 1 || rows[0]["preconfigured"] != true {
		return fmt.Errorf("preconfigured plugin source %s conflicts with an existing source", source.ID)
	}
	installed, err := store.Rows(ctx, db, "SELECT id,package_id,capability_id FROM plugin_installations WHERE source_id=$1 FOR UPDATE", source.ID)
	if err != nil {
		return err
	}
	if len(installed) > 1 || len(installed) == 1 &&
		(installed[0]["package_id"] != source.PackageID || installed[0]["capability_id"] != source.CapabilityID) {
		return fmt.Errorf("preconfigured plugin source %s conflicts with an installed plugin", source.ID)
	}
	if rows[0]["source_type"] == "mts_link" && source.PackageID == "mts_link_meetings" &&
		source.CapabilityID == "transcripts" && len(installed) == 0 && rows[0]["credential_encrypted"] == nil {
		// An unconfigured legacy source can keep its ID and imported events.
		// Sources with credentials are migrated by the package installer.
		if _, err := db.Exec(ctx, "UPDATE communication_sources SET source_type='plugin' WHERE id=$1", source.ID); err != nil {
			return err
		}
		rows[0]["source_type"] = "plugin"
	}
	if rows[0]["source_type"] != nil && rows[0]["source_type"] != "plugin" {
		return fmt.Errorf("preconfigured plugin source %s conflicts with an existing source", source.ID)
	}
	sum := sha256.Sum256([]byte(source.ID))
	id := "cfg_" + hex.EncodeToString(sum[:12])
	if len(installed) == 1 {
		id = str(installed[0], "id")
	} else {
		encoded, err := json.Marshal(manifest)
		if err != nil {
			return err
		}
		permissions, err := json.Marshal(capability["permissions"])
		if err != nil {
			return err
		}
		encrypted, err := s.Config.Encrypt(pluginSecret())
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
		package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id)
		VALUES($1,$2,$3,$4,false,$5,$6,$7,$8,$9,$10)`, id, source.ID, encrypted, permissions,
			template["package_version"], template["package_sha256"], encoded, template["package_bytes"],
			source.PackageID, source.CapabilityID)
		if err != nil {
			return err
		}
	}
	if len(source.Settings) == 0 {
		return nil
	}
	path := s.pluginSettingsPath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), id+"-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := temp.Chmod(0600); err != nil {
		return err
	}
	settings, err := json.Marshal(source.Settings)
	if err != nil {
		return err
	}
	if _, err := temp.Write(settings); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func validatePreconfiguredPluginSettings(source config.SourceDefaults, fields []any) error {
	allowed := map[string]M{}
	for _, raw := range fields {
		field := M(raw.(map[string]any))
		allowed[str(field, "id")] = field
	}
	for key, value := range source.Settings {
		value := value.(string)
		field, ok := allowed[key]
		if !ok {
			return fmt.Errorf("preconfigured plugin source %s has unknown setting %s", source.ID, key)
		}
		if boolean(field, "table") && !validPluginStatusTable(value) {
			return fmt.Errorf("preconfigured plugin source %s has invalid table setting %s", source.ID, key)
		}
		if options, ok := field["options"].([]any); ok && len(options) > 0 && value != "" {
			valid := false
			for _, raw := range options {
				valid = valid || str(M(raw.(map[string]any)), "value") == value
			}
			if !valid {
				return fmt.Errorf("preconfigured plugin source %s has invalid option %s", source.ID, key)
			}
		}
	}
	return nil
}
