package server

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Each source owns a separate snapshot. Only an explicit successful finish may
// remove documents; failed pagination or an interrupted process keeps old data.
func (s *Server) pluginKnowledgeRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/documents:sync", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginDocumentWrite)
		var body M
		if json.Unmarshal(raw, &body) != nil || body == nil {
			fail(422, "Invalid document synchronization")
		}
		enum(body, "action", "begin", "touch", "put", "remove", "finish")
		scan := str(body, "scan_id")
		if !validUUID(scan) {
			fail(422, "Invalid scan_id")
		}
		settings, err := s.effectivePluginSettings(q.Context, q.db, str(plugin, "id"))
		check(err)
		signature := ragDigest(string(must(json.Marshal(settings))))
		if str(body, "action") == "begin" {
			q.exec(`INSERT INTO plugin_document_scans(plugin_id,scan_id,configuration_hash) VALUES($1,$2,$3)
    ON CONFLICT(plugin_id) DO UPDATE SET scan_id=excluded.scan_id,configuration_hash=excluded.configuration_hash,
    completed=CASE WHEN plugin_document_scans.scan_id=excluded.scan_id THEN plugin_document_scans.completed ELSE false END,updated_at=now()`, plugin["id"], scan, signature)
			return M{"scan_id": scan}
		}
		rows := q.rows("SELECT * FROM plugin_document_scans WHERE plugin_id=$1 AND scan_id=$2 AND configuration_hash=$3 FOR UPDATE", plugin["id"], scan, signature)
		if len(rows) != 1 {
			fail(409, "Document scan is no longer current")
		}
		if boolean(rows[0], "completed") {
			if str(body, "action") == "finish" {
				return M{"complete": true}
			}
			fail(409, "Document scan is complete")
		}
		source := str(plugin, "source_id")
		if str(body, "action") == "finish" {
			q.exec("DELETE FROM rag_documents WHERE kind='plugin' AND source_id=$1 AND metadata->>'scan_id' IS DISTINCT FROM $2", source, scan)
			q.exec("UPDATE plugin_document_scans SET completed=true,updated_at=now() WHERE plugin_id=$1", plugin["id"])
			q.exec("UPDATE communication_sources SET last_sync_at=now(),last_error=NULL WHERE id=$1", source)
			return M{"complete": true}
		}
		doc := obj(body, "document")
		textField(doc, "id", 1, 512, true)
		origin := str(plugin, "id") + ":" + str(doc, "id")
		if str(body, "action") == "remove" {
			q.exec("DELETE FROM rag_documents WHERE kind='plugin' AND origin_id=$1 AND source_id=$2", origin, source)
			return M{"removed": true}
		}
		textField(doc, "version", 1, 256, true)
		projects, scoped := q.confluenceDocumentProjects(plugin, doc, settings)
		if str(body, "action") == "touch" {
			result, err := q.db.Exec(q.Context, `UPDATE rag_documents SET metadata=jsonb_set(metadata,'{scan_id}',to_jsonb($3::text))
    WHERE kind='plugin' AND origin_id=$1 AND source_id=$2 AND metadata->>'external_version'=$4`, origin, source, scan, doc["version"])
			check(err)
			if result.RowsAffected() == 1 && scoped {
				q.exec(`UPDATE rag_documents SET metadata=metadata || $2::jsonb WHERE kind='plugin' AND origin_id=$1`, origin, workflowJSON(M{"project_ids": projects, "scope_ids": doc["scope_ids"], "scope_active": true}))
				q.ragRememberAnalysis(q.one(`SELECT * FROM rag_documents WHERE kind='plugin' AND origin_id=$1`, origin))
			}
			return M{"unchanged": result.RowsAffected() == 1}
		}
		if str(body, "action") != "put" {
			fail(422, "Document action is required")
		}
		textField(doc, "title", 1, 1000, true)
		textField(doc, "content", 1, 2<<20, true)
		textField(doc, "url", 1, 4096, true)
		reference, err := url.Parse(str(doc, "url"))
		if err != nil || reference.Scheme != "https" || reference.Hostname() == "" || reference.User != nil || strings.ContainsRune(str(doc, "content"), 0) {
			fail(422, "Invalid document")
		}
		dateField(doc, "updated_at", true)
		metadata := M{"url": doc["url"], "external_id": doc["id"], "external_version": doc["version"], "external_updated_at": doc["updated_at"], "plugin_id": plugin["id"], "scan_id": scan}
		if scoped {
			metadata["project_ids"] = projects
			metadata["scope_ids"] = doc["scope_ids"]
			metadata["scope_active"] = true
		}
		stored := q.ragPutDocument("plugin", origin, source, "", str(doc, "title"), str(doc, "content"), metadata)
		return M{"id": stored["id"], "state": stored["state"]}
	})
}
