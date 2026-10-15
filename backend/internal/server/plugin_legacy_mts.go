package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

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
		clone := sourcePluginManifest(manifest, capability)
		q.exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,
			configuration_completed_at,package_version,package_sha256,package_manifest,package_bytes,package_id,capability_id)
			VALUES($1,$2,$3,$4,$5,now(),$6,$7,$8,$9,$10,$11)`, id, source["id"],
			must(q.server.Config.Encrypt(pluginSecret())), must(json.Marshal(capability.Permissions)),
			boolean(source, "enabled"), manifest.Version, digest, must(json.Marshal(clone)), raw, manifest.ID, capability.ID)
		q.exec("UPDATE communication_sources SET source_type='plugin',credential_encrypted=NULL,updated_at=now() WHERE id=$1", source["id"])
		q.exec("DELETE FROM component_statuses WHERE id=$1", "source-"+str(source, "id"))
	}
}

// Legacy source adapters are registered at the migration boundary. The
// generic package installer does not depend on a vendor's package identifier.
var legacySourceMigrationAdapters = map[string]func(*request, pluginManifest, []byte, string){
	"mts_link_meetings": (*request).migrateMTSLinkSources,
}

func (q *request) migrateLegacyPluginSources(manifest pluginManifest, raw []byte, digest string) {
	if migrate := legacySourceMigrationAdapters[manifest.ID]; migrate != nil {
		migrate(q, manifest, raw, digest)
	}
}
