package server

import (
	"encoding/json"
	"github.com/dlclark/regexp2"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/safelog"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

const mtsPattern = config.MTSLinkPattern

var sourceID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func newID() string { return store.UUID() }
func (q *request) sourceRead(row M, external bool) M {
	row["tags"] = q.rows("SELECT t.id,t.name,t.parent_id FROM tags t JOIN communication_source_tags st ON st.tag_id=t.id WHERE st.source_id=$1 ORDER BY t.name", row["id"])
	paths := q.projectPaths()
	for _, tag := range row["tags"].([]M) {
		tag["path"] = paths[str(tag, "id")]
	}
	if str(row, "source_type") == "folder" {
		folder := q.one(`SELECT f.*,(SELECT count(*) FROM rag_documents d WHERE d.folder_id=f.id) AS document_count FROM rag_folders f WHERE source_id=$1`, row["id"])
		row["folder"] = folder
		row["last_sync_at"], row["last_error"] = folder["scanned_at"], folder["error"]
	}
	if external {
		return project("ExternalTaskSourceRead", row)
	}
	row["credential_configured"] = str(row, "credential_encrypted") != "" || q.fileSourceCredential(row) != ""
	if row["source_type"] == "mcp" {
		if cache := q.mcpCached(row); cache != nil {
			row["mcp"] = M{"tool_count": len(workflowRecords(cache["tools"])), "server_name": cache["server_name"], "protocol_version": cache["protocol_version"], "catalog_updated_at": cache["updated_at"]}
		}
	}
	row["refresh_token_configured"] = false
	if str(row, "source_type") == "mts_link" && str(row, "credential_encrypted") != "" {
		plain := must(q.server.Config.Decrypt(str(row, "credential_encrypted")))
		row["refresh_token_configured"] = strings.HasPrefix(plain, "mts-link-tokens:v1:")
	}
	settings := obj(row, "settings")
	if _, ok := settings["link_patterns"]; !ok {
		settings["link_patterns"] = []string{}
		if row["source_type"] == "mts_link" {
			settings["link_patterns"] = []string{mtsPattern}
		}
	}
	row["settings"] = settings
	return project("SourceRead", row)
}
func (q *request) tags(source string, ids any) {
	a, ok := ids.([]any)
	if !ok {
		fail(422, "tag_ids must be an array")
	}
	seen := map[string]bool{}
	for _, id := range a {
		s, ok := id.(string)
		if !ok {
			fail(422, "Invalid tag ID")
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		if len(q.rows("SELECT id FROM tags WHERE id::text=$1", s)) == 0 {
			fail(422, "One or more tags do not exist")
		}
	}
	q.exec("DELETE FROM communication_source_tags WHERE source_id=$1", source)
	for id := range seen {
		q.exec("INSERT INTO communication_source_tags (source_id,tag_id) VALUES ($1,$2)", source, id)
	}
	for _, doc := range q.rows("SELECT * FROM rag_documents WHERE source_id=$1 AND kind IN ('thread','result')", source) {
		q.ragRememberAnalysis(doc)
	}
}
func (q *request) saveSource(m M, existing M) M {
	if str(m, "source_type") == "mcp" || str(existing, "source_type") == "mcp" {
		return q.saveMCPSource(m, existing)
	}
	if str(m, "source_type") == "folder" || str(existing, "source_type") == "folder" {
		return q.saveFolderSource(m, existing)
	}
	textField(m, "id", 1, 128, true)
	id := str(m, "id")
	if !sourceID.MatchString(id) {
		fail(422, "Invalid source ID")
	}
	textField(m, "label", 1, 255, true)
	enum(m, "source_type", "imap", "exchange", "mts_link", "external_tasks")
	if str(m, "source_type") == "" {
		fail(422, "source_type is required")
	}
	if _, ok := m["enabled"]; !ok {
		m["enabled"] = true
	}
	if _, ok := m["enabled"].(bool); !ok {
		fail(422, "Invalid enabled")
	}
	fields := map[string][]string{"imap": {"host", "port", "tls", "username", "inbox_folder", "sent_folder"}, "exchange": {"ews_url", "primary_smtp_address", "username", "auth_type", "inbox_folder", "sent_folder"}, "mts_link": {"base_url", "poll_interval_seconds"}, "external_tasks": {}}
	settings := pick(obj(m, "settings"), append(fields[str(m, "source_type")], "link_patterns", "initial_assignment_days")...)
	if _, ok := settings["initial_assignment_days"]; !ok {
		if existing == nil {
			settings["initial_assignment_days"] = num(obj(q.settings(), "communication_sources"), "initial_sync_days")
		} else if value, present := obj(existing, "settings")["initial_assignment_days"]; present {
			settings["initial_assignment_days"] = value
		}
	}
	if err := config.ValidateInitialAssignmentDays(config.Object(settings)); err != nil {
		fail(422, err.Error())
	}
	if _, ok := settings["link_patterns"]; !ok {
		settings["link_patterns"] = []any{}
		if m["source_type"] == "mts_link" {
			settings["link_patterns"] = []any{mtsPattern}
		}
		if existing != nil && existing["source_type"] == m["source_type"] {
			if v, ok := obj(existing, "settings")["link_patterns"]; ok {
				settings["link_patterns"] = v
			}
		}
	}
	validatePatterns(settings["link_patterns"])
	credential := str(m, "credential")
	if credential == "" && existing != nil {
		credential = str(existing, "credential_encrypted")
		if credential == "" {
			candidate := M{"id": id, "source_type": m["source_type"], "settings": settings, "preconfigured": existing["preconfigured"]}
			credential = q.fileSourceCredential(candidate)
		}
	}
	if boolean(m, "enabled") {
		required := map[string][]string{"imap": {"host", "port", "username"}, "exchange": {"ews_url", "primary_smtp_address", "username"}, "mts_link": {"base_url"}}
		for _, k := range required[str(m, "source_type")] {
			if settings[k] == nil || settings[k] == "" {
				fail(422, "Missing source connection settings")
			}
		}
		if m["source_type"] != "external_tasks" && credential == "" {
			fail(422, "Source credential is required")
		}
	}
	if v, ok := settings["base_url"]; ok {
		u, e := url.Parse(str(settings, "base_url"))
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			fail(422, "Invalid source base_url")
		}
		settings["base_url"] = strings.TrimRight(v.(string), "/")
	}
	if existing != nil && existing["source_type"] == "mts_link" && obj(existing, "settings")["base_url"] != settings["base_url"] && str(m, "credential") == "" && credential != "" {
		fail(422, "Для смены шлюза укажите новый access token")
	}
	v := pick(m, "id", "label", "source_type", "enabled")
	v["settings"] = settings
	v["last_error"] = nil
	v["last_verified_at"] = nil
	if str(m, "credential") != "" {
		v["credential_encrypted"] = must(q.server.Config.Encrypt(str(m, "credential")))
	}
	var row M
	if existing == nil {
		row = q.insert("communication_sources", v)
	} else {
		delete(v, "id")
		row = q.update("communication_sources", id, v)
		previousConnection, nextConnection := copyMap(obj(existing, "settings")), copyMap(settings)
		delete(previousConnection, "initial_assignment_days")
		delete(nextConnection, "initial_assignment_days")
		before, _ := json.Marshal(previousConnection)
		after, _ := json.Marshal(nextConnection)
		if string(before) != string(after) || existing["source_type"] != m["source_type"] || (!boolean(existing, "enabled") && boolean(m, "enabled")) {
			q.exec("DELETE FROM source_cursors WHERE source_id=$1", id)
		}
	}
	if ids, ok := m["tag_ids"]; ok && ids != nil {
		q.tags(id, ids)
	}
	return q.sourceRead(row, false)
}
func validatePatterns(value any) {
	a, ok := value.([]any)
	if !ok {
		fail(422, "link_patterns must be an array")
	}
	if len(a) > 20 {
		fail(422, "Too many link patterns")
	}
	for _, v := range a {
		s, ok := v.(string)
		if !ok || len(s) == 0 || len(s) > 1024 {
			fail(422, "Invalid link pattern")
		}
		r, e := compileLinkPattern(s)
		if e != nil || r.GroupNumberFromName("meeting_id") < 0 {
			fail(422, "В правиле ссылки нужна именованная группа (?P<meeting_id>...)")
		}
	}
}
func (q *request) settingsRead() M {
	settings := q.settings()
	delete(settings, "llm_prompt_corrections")
	settings["llm"] = llmGenerationSettings(obj(settings, "llm"))
	delete(settings, "embedding_api_key_encrypted")
	delete(settings, "embedding_api_key_cleared")
	rows := q.rows("SELECT * FROM system_settings WHERE id=1")
	firebase, key := false, q.fileLLMKey() != ""
	if len(rows) > 0 {
		firebase = str(rows[0], "firebase_credentials_encrypted") != ""
		key = str(obj(rows[0], "payload"), "llm_api_key_encrypted") != "" || (key && !boolean(obj(rows[0], "payload"), "llm_api_key_cleared"))
		if id := str(obj(rows[0], "payload"), "llm_default_connection_id"); id != "" {
			selected := q.rows("SELECT api_key_encrypted FROM llm_connections WHERE id=$1", id)
			key = len(selected) > 0 && str(selected[0], "api_key_encrypted") != ""
		}
	}
	return M{"settings": settings, "local_web_only": q.server.Config.LocalOnly, "firebase_configured": firebase, "llm_api_key_configured": key, "filter_reconciliation": nil, "identity_requeued": nil}
}
func (s *Server) adminRoutes() {
	s.localModelRoutes()
	s.llmRoutingRoutes()
	s.setupWizardRoutes()
	s.mobileIdentityRoutes()
	s.gatewayRoutes()
	s.route("GET /api/v1/admin/logs", false, func(q *request) any {
		cursor, err := safelog.Cursor(q.r.URL.Query().Get("after"))
		if err != nil {
			fail(422, "Invalid log cursor")
		}
		items, next, err := safelog.Read(safelog.Path(s.Config.DataDir), cursor)
		if err != nil {
			fail(503, "Logs unavailable")
		}
		q.w.Header().Set("Cache-Control", "no-store")
		result := M{"items": items, "next": next}
		if _, configured := localLLMURL(); configured == nil {
			result["llama_logs"] = q.localModelMaintenance("diagnose", M{"action": "logs", "cursor": q.r.URL.Query().Get("llama_after")}, "")
		}
		return result
	})
	s.route("GET /api/v1/admin/settings", false, func(q *request) any { return q.settingsRead() })
	s.route("POST /api/v1/admin/llm/models", false, func(q *request) any { return q.availableLLMModels() })
	s.route("GET /api/v1/admin/signature-image-candidates", false, func(q *request) any { return q.signatureImageCandidates() })
	s.route("PUT /api/v1/admin/settings", true, func(q *request) any {
		m := q.body()
		if _, ok := m["settings"].(map[string]any); !ok {
			fail(422, "settings must be an object")
		}
		if _, exists := obj(m, "settings")["llm_prompt_corrections"]; exists {
			fail(422, "Персональные коррекции запросов удалены")
		}
		if _, exists := obj(obj(m, "settings"), "llm")["prompt_correction"]; exists {
			fail(422, "Персональные коррекции запросов удалены")
		}
		if value, exists := obj(m, "settings")["relationships"]; exists {
			if _, ok := value.(map[string]any); !ok {
				fail(422, "relationships must be an object")
			}
		}
		validateRelationships(obj(obj(m, "settings"), "relationships"))
		rows := q.rows("SELECT * FROM system_settings WHERE id=1 FOR UPDATE")
		previous := q.settings()
		incoming := config.Object(obj(m, "settings"))
		p := config.Merge(config.Object(q.settings()), incoming)
		config.MigrateMailSignature(p, incoming)
		config.MigrateMeetingAutomation(p, incoming)
		if builtinLLMProvider(config.Text(config.Section(p, "llm"), "provider")) {
			base, err := builtinLLMURL(config.Text(config.Section(p, "llm"), "provider"))
			if err != nil {
				fail(422, err.Error())
			}
			config.Section(p, "llm")["base_url"] = base
			m["llm_api_key"] = ""
		}
		if e := config.Validate(p); e != nil {
			fail(422, e.Error())
		}
		for _, pair := range [][2]string{{"server", "data_dir"}, {"server", "local_web_only"}, {"llm", "api_key"}, {"document_parser", "base_url"}, {"identity", "addresses"}, {"communication_sources", "items"}, {"notifications", "firebase_credentials"}} {
			delete(config.Section(p, pair[0]), pair[1])
		}
		delta := config.Difference(q.server.Config.Defaults(), p)
		q.embeddingKey(delta, previous, M(p), m)
		v := M{"payload": delta}
		if len(rows) > 0 {
			if key := str(obj(rows[0], "payload"), "llm_api_key_encrypted"); key != "" {
				delta["llm_api_key_encrypted"] = key
			}
			if boolean(obj(rows[0], "payload"), "llm_api_key_cleared") {
				delta["llm_api_key_cleared"] = true
			}
		}
		key := strings.TrimSpace(str(m, "llm_api_key"))
		previousLLM, nextLLM := obj(previous, "llm"), obj(M(p), "llm")
		oldEndpoint, _ := modelListURL(str(previousLLM, "provider"), str(previousLLM, "base_url"))
		newEndpoint, _ := modelListURL(str(nextLLM, "provider"), str(nextLLM, "base_url"))
		if key == "" && (previousLLM["provider"] != nextLLM["provider"] || oldEndpoint != newEndpoint) {
			delete(delta, "llm_api_key_encrypted")
			delta["llm_api_key_cleared"] = true
		}
		if key != "" && boolean(m, "clear_llm_api_key") {
			fail(422, "Нельзя одновременно заменить и удалить API_KEY")
		}
		if key != "" {
			if len(key) > 8192 {
				fail(422, "Invalid API_KEY")
			}
			for _, c := range key {
				if c < 33 || c > 126 {
					fail(422, "Invalid API_KEY")
				}
			}
			delta["llm_api_key_encrypted"] = must(q.server.Config.Encrypt(key))
			delete(delta, "llm_api_key_cleared")
		}
		if boolean(m, "clear_llm_api_key") {
			delete(delta, "llm_api_key_encrypted")
			delta["llm_api_key_cleared"] = true
		}
		if len(rows) > 0 && key == "" && !boolean(m, "clear_llm_api_key") &&
			previousLLM["provider"] == nextLLM["provider"] && oldEndpoint == newEndpoint && previousLLM["model"] == nextLLM["model"] {
			if id := str(obj(rows[0], "payload"), "llm_default_connection_id"); id != "" {
				delta["llm_default_connection_id"] = id
			}
		}
		if firebase := str(m, "firebase_credentials_json"); firebase != "" {
			var account M
			if json.Unmarshal([]byte(firebase), &account) != nil || str(account, "project_id") == "" {
				fail(422, "Firebase service account JSON is invalid")
			}
			v["firebase_credentials_encrypted"] = must(q.server.Config.Encrypt(firebase))
		}
		if len(rows) == 0 {
			v["id"] = 1
			q.insert("system_settings", v)
		} else {
			q.update("system_settings", 1, v)
		}
		previousModel, nextModel := copyMap(obj(previous, "llm")), copyMap(obj(M(p), "llm"))
		delete(previousModel, "max_parallel_requests")
		delete(nextModel, "max_parallel_requests")
		delete(previousModel, "thinking_mode")
		delete(nextModel, "thinking_mode")
		delete(previousModel, "chat_history_logging")
		delete(nextModel, "chat_history_logging")
		if hash(previousModel) != hash(nextModel) || key != "" || boolean(m, "clear_llm_api_key") {
			q.exec("UPDATE setup_wizard_state SET llm_verified=false,updated_at=now() WHERE id=1")
		}
		if hash(previous["identity"]) != hash(p["identity"]) || hash(previous["relationships"]) != hash(p["relationships"]) {
			q.exec("UPDATE setup_wizard_state SET identity_verified=false,updated_at=now() WHERE id=1")
		}
		result := q.settingsRead()
		if hash(previous["embedding"]) != hash(p["embedding"]) {
			if warning := q.embeddingRuntime(obj(M(p), "embedding")); warning != "" {
				result["embedding_runtime_warning"] = warning
			}
		}
		if hash(previous["analysis_filters"]) != hash(p["analysis_filters"]) {
			q.exec("INSERT INTO analysis_filter_jobs DEFAULT VALUES")
			q.exec("SELECT pg_notify('improver_processing_wake','')")
			result["filter_reconciliation"] = M{"state": "queued"}
		}
		if hash(previous["identity"]) != hash(p["identity"]) {
			result["identity_requeued"] = q.requeueIdentity()
		}
		return result
	})
	s.route("GET /api/v1/admin/sources", true, func(q *request) any {
		check(s.migrateLegacySourceSettings(q.Context, q.db))
		out := []M{}
		for _, r := range q.rows("SELECT * FROM communication_sources s WHERE " + dataSourceFilter + " ORDER BY s.label") {
			out = append(out, q.sourceRead(r, false))
		}
		return out
	})
	s.route("POST /api/v1/admin/sources", true, func(q *request) any { q.status = 201; return q.saveSource(q.body(), nil) })
	s.route("PUT /api/v1/admin/sources/{source}", true, func(q *request) any {
		id := q.r.PathValue("source")
		row := q.get("communication_sources", id)
		m := q.body()
		if m["id"] != id {
			fail(409, "Source ID cannot be changed")
		}
		return q.saveSource(m, row)
	})
	s.route("DELETE /api/v1/admin/sources/{source}", true, func(q *request) any {
		id := q.r.PathValue("source")
		row := q.get("communication_sources", id)
		if len(q.rows("SELECT id FROM plugin_installations WHERE source_id=$1", id)) > 0 {
			fail(409, "Управляйте этим источником во вкладке Плагины")
		}
		if boolean(row, "preconfigured") {
			q.exec("UPDATE communication_sources SET configuration_deleted=true,enabled=false WHERE id=$1", id)
		} else {
			q.exec("DELETE FROM communication_sources WHERE id=$1", id)
		}
		q.exec("DELETE FROM component_statuses WHERE id=$1 AND component_type='event_loader'", "source-"+id)
		q.wfExec(`DELETE FROM wf_sessions WHERE id=$1`, "mcp-tools:"+id)
		q.exec("DELETE FROM daily_plans")
		q.status = 204
		return nil
	})
	s.projectRoutes()
	s.route("POST /api/v1/admin/source-link-preview", false, func(q *request) any {
		m := q.body()
		validatePatterns(m["patterns"])
		matches := []M{}
		u, e := url.Parse(str(m, "url"))
		if e == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "http" || u.Scheme == "https") {
			for _, pattern := range stringsArray(m["patterns"]) {
				re := must(compileLinkPattern(pattern))
				match, err := re.FindStringMatch(str(m, "url"))
				if err == nil && match != nil && match.String() == str(m, "url") {
					id := match.GroupByName("meeting_id").String()
					if regexp.MustCompile(`^[\pL\pN_.-]{1,128}$`).MatchString(id) {
						matches = append(matches, M{"source_id": m["source_id"], "source_type": m["source_type"], "meeting_id": id})
						break
					}
				}
			}
		}
		return M{"matches": matches}
	})
}

func compileLinkPattern(pattern string) (*regexp2.Regexp, error) {
	r, e := regexp2.Compile(strings.ReplaceAll(pattern, "(?P<", "(?<"), 0)
	if e == nil {
		r.MatchTimeout = 20 * time.Millisecond
	}
	return r, e
}
