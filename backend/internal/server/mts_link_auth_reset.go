package server

// This fixed operation deliberately has no source ID or path argument. Refuse
// ambiguous installations rather than clearing an arbitrary account's tokens.
func (s *Server) mtsLinkAuthResetRoutes() {
	s.route("POST /api/v1/admin/mts-link/authorization:reset", true, func(q *request) any {
		body := q.body()
		if len(body) != 1 || body["confirm"] != true {
			fail(422, "Подтвердите сброс авторизации МТС Линк")
		}
		rows := q.rows(`SELECT id,source_id FROM plugin_installations WHERE package_id='mts_link_meetings'
		 AND NOT is_template AND NOT is_adapter ORDER BY id LIMIT 2 FOR UPDATE`)
		if len(rows) != 1 {
			fail(409, "Для сброса должен существовать ровно один источник МТС Линк")
		}
		id := str(rows[0], "id")
		settings, err := readPluginConfig(s.pluginSettingsPath(id))
		if err != nil || settings == nil {
			fail(409, "Не удалось прочитать настройки источника МТС Линк")
		}
		delete(settings, "access_token")
		delete(settings, "refresh_token")
		q.exec(`UPDATE plugin_installations SET enabled=false,configuration_completed_at=NULL,runtime_state='STOPPED',runtime_error='',updated_at=now() WHERE id=$1`, id)
		q.exec("UPDATE communication_sources SET enabled=false,last_error=NULL WHERE id=$1", rows[0]["source_id"])
		// signedPlugin holds the same row lock. A concurrent token refresh
		// cannot repopulate this cache after the source has been disabled.
		q.exec("DELETE FROM plugin_context_entries WHERE plugin_id=$1 AND key='mts_tokens'", id)
		q.disableResourceRules(id)
		if err := writePluginConfig(s.pluginSettingsPath(id), settings); err != nil {
			fail(500, "Не удалось сохранить настройки источника МТС Линк")
		}
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"reset": true, "sources": 1, "enabled": false, "reauthorization_required": true}
	})
}
