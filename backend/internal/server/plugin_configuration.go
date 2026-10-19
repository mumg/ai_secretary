package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

func validPluginConfiguration(fields []pluginSettingsField, flows []pluginAuthFlow, steps []pluginConfigurationStep) bool {
	defs := map[string]pluginSettingsField{}
	for _, field := range fields {
		defs[field.ID] = field
		if field.CatalogSearch && (field.CatalogHandler == "" || field.Secret || field.Hidden || field.ProjectMapping) || len([]rune(field.CatalogPlaceholder)) > 200 {
			return false
		}
		if field.ProjectMapping && (!field.Table || field.CatalogHandler == "" || field.Secret || field.Hidden) {
			return false
		}
		if field.Scope != "" && field.Scope != "adapter" && field.Scope != "source" {
			return false
		}
		if field.IntegerMin != 0 && field.IntegerMax == 0 ||
			field.IntegerMax != 0 && (field.IntegerMin < 0 || field.IntegerMax < field.IntegerMin ||
				field.Table || field.Secret || field.Multiline || len(field.Options) > 0) {
			return false
		}
		if len(field.Options) > 16 || len(field.Options) > 0 && (field.Secret || field.Hidden || field.Multiline || field.Table) ||
			field.Table && (field.Secret || field.Hidden || field.Multiline || field.Required && field.CatalogHandler == "") {
			return false
		}
		seen := map[string]bool{}
		for _, option := range field.Options {
			if !sourceID.MatchString(option.Value) || seen[option.Value] || clean(option.Label) == "" || len(option.Label) > 200 {
				return false
			}
			seen[option.Value] = true
		}
	}
	validWhen := func(when *pluginSettingCondition) bool {
		if when == nil {
			return true
		}
		selector := defs[when.Field]
		if selector.When != nil {
			return false
		}
		for _, option := range selector.Options {
			if option.Value == when.Equals {
				return true
			}
		}
		return false
	}
	for _, field := range fields {
		if !validWhen(field.When) {
			return false
		}
	}
	flowIDs := map[string]bool{}
	for _, flow := range flows {
		if !validWhen(flow.When) {
			return false
		}
		flowIDs[flow.ID] = true
	}
	if len(steps) > 16 {
		return false
	}
	seen, covered := map[string]bool{}, map[string]bool{}
	for _, step := range steps {
		if !sourceID.MatchString(step.ID) || seen[step.ID] || clean(step.Label) == "" || len(step.Label) > 200 || !validWhen(step.When) ||
			len(step.Fields) == 0 && step.AuthFlow == "" || step.AuthFlow != "" && !flowIDs[step.AuthFlow] {
			return false
		}
		seen[step.ID] = true
		for _, id := range step.Fields {
			if defs[id].ID == "" || defs[id].Hidden || covered[id] {
				return false
			}
			covered[id] = true
		}
	}
	if len(steps) > 0 {
		for _, field := range fields {
			if !field.Hidden && !covered[field.ID] {
				return false
			}
		}
	}
	return true
}

func pluginSettingApplies(def M, settings map[string]string) bool {
	when := obj(def, "when")
	return len(when) == 0 || settings[str(when, "field")] == str(when, "equals")
}

// Data-selection options must not invalidate an existing login. Only connection
// addresses and selectors that control authentication can reset credentials.
func pluginAuthenticationSetting(manifest M, key string) bool {
	if key == "auth_type" || sourceAddressField(manifest, key) {
		return true
	}
	for _, raw := range array(manifest["settings_fields"]) {
		field := M(raw.(map[string]any))
		if boolean(field, "secret") && str(obj(field, "when"), "field") == key {
			return true
		}
	}
	for _, raw := range array(manifest["auth_flows"]) {
		if str(obj(M(raw.(map[string]any)), "when"), "field") == key {
			return true
		}
	}
	return false
}

func validPluginStatusTable(value string) bool { return validPluginSelectionTable(value, 50) }

func validPluginSelectionTable(value string, max int) bool {
	var statuses []string
	if json.Unmarshal([]byte(value), &statuses) != nil || statuses == nil || len(statuses) > max {
		return false
	}
	seen := map[string]bool{}
	for _, status := range statuses {
		name := strings.TrimSpace(status)
		if name == "" || name != status || len([]rune(name)) > 100 || strings.ContainsAny(name, "\r\n\t") || seen[strings.ToLower(name)] {
			return false
		}
		seen[strings.ToLower(name)] = true
	}
	return true
}

func validPluginSettingTable(field M, value string) bool {
	if boolean(field, "project_mapping") {
		var mapping map[string]string
		if json.Unmarshal([]byte(value), &mapping) == nil && mapping != nil {
			if len(mapping) > pluginTableMax(field) {
				return false
			}
			for id, project := range mapping {
				if !sourceID.MatchString(id) || len(id) > 100 || project != "root" && !validUUID(project) {
					return false
				}
			}
			return true
		}
	}
	return validPluginSelectionTable(value, pluginTableMax(field))
}

func pluginTableMax(field M) int {
	if str(field, "id") == "project_mappings" {
		return 1 << 20
	}
	if str(field, "catalog_handler") != "" {
		return 500
	}
	return 50
}

func (s *Server) pluginConfigurationReady(id string, manifest M) bool {
	fields, _ := manifest["settings_fields"].([]any)
	if len(fields) == 0 {
		return true
	}
	settings := map[string]string{}
	values, err := s.effectivePluginSettings(context.Background(), s.Pool, id)
	settings = values
	if err != nil {
		return false
	}
	for _, raw := range fields {
		field := M(raw.(map[string]any))
		if !pluginSettingApplies(field, settings) {
			continue
		}
		value := strings.TrimSpace(settings[str(field, "id")])
		if boolean(field, "table") && value != "" && !validPluginSettingTable(field, value) {
			return false
		}
		if boolean(field, "required") {
			if value == "" {
				return false
			}
			if boolean(field, "table") {
				var selected []string
				if boolean(field, "project_mapping") {
					var mapping map[string]string
					if json.Unmarshal([]byte(value), &mapping) == nil {
						for id := range mapping {
							selected = append(selected, id)
						}
					} else {
						_ = json.Unmarshal([]byte(value), &selected)
					}
				} else {
					_ = json.Unmarshal([]byte(value), &selected)
				}
				if len(selected) == 0 {
					return false
				}
			}
		}
		if !validPluginInteger(field, value) {
			return false
		}
		options, _ := field["options"].([]any)
		if len(options) > 0 && value != "" {
			found := false
			for _, option := range options {
				found = found || str(M(option.(map[string]any)), "value") == value
			}
			if !found {
				return false
			}
		}
	}
	steps, _ := manifest["configuration_steps"].([]any)
	flows, _ := manifest["auth_flows"].([]any)
	for _, raw := range steps {
		step := M(raw.(map[string]any))
		if !pluginSettingApplies(step, settings) || str(step, "auth_flow") == "" {
			continue
		}
		for _, rawFlow := range flows {
			flow := M(rawFlow.(map[string]any))
			if str(flow, "id") == str(step, "auth_flow") && settings[str(flow, "credential_field")] == "" {
				return false
			}
		}
	}
	return true
}

func validPluginInteger(field M, value string) bool {
	if int(num(field, "integer_max")) == 0 || value == "" {
		return true
	}
	parsed, err := strconv.Atoi(value)
	return err == nil && parsed >= int(num(field, "integer_min")) && parsed <= int(num(field, "integer_max"))
}

func (s *Server) pluginConfigurationRoutes() {
	s.route("POST /api/v1/admin/plugins/{plugin}/settings/{field}/catalog", true, func(q *request) any {
		id, fieldID := q.r.PathValue("plugin"), q.r.PathValue("field")
		if !sourceID.MatchString(id) || !sourceID.MatchString(fieldID) {
			fail(404, "Plugin catalog not found")
		}
		row := q.one(`SELECT p.source_id,p.package_id,p.package_sha256,p.package_manifest,p.is_template,
			s.enabled FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.id=$1`, id)
		if boolean(row, "is_template") {
			fail(404, "Plugin catalog not found")
		}
		var handler string
		remoteSearch := false
		fields, _ := obj(row, "package_manifest")["settings_fields"].([]any)
		for _, raw := range fields {
			field := M(raw.(map[string]any))
			if str(field, "id") == fieldID {
				handler = str(field, "catalog_handler")
				remoteSearch = boolean(field, "catalog_search")
				break
			}
		}
		if handler == "" {
			fail(404, "Plugin catalog not found")
		}
		settings, err := s.effectivePluginSettings(q.Context, q.db, id)
		check(err)
		input := M{"action": "catalog", "field": fieldID}
		if remoteSearch {
			b := q.body()
			query := strings.TrimSpace(str(b, "query"))
			if len([]rune(query)) > 500 {
				fail(422, "Поисковый запрос слишком длинный")
			}
			input["query"] = query
			if fieldID == "tracking_scopes" {
				input["scope_type"] = str(b, "scope_type")
			}
			if ids, ok := b["ids"]; ok {
				rows := stringsArray(ids)
				if len(rows) > 500 {
					fail(422, "Слишком много выбранных значений")
				}
				input["ids"] = rows
			}
		}
		result := q.runPluginAuth(id, row, M{"handler": handler}, settings, input)
		items, ok := result["items"].([]any)
		if !ok || len(items) > 5000 {
			fail(502, "Invalid plugin catalog")
		}
		seen := map[string]bool{}
		cleanItems := make([]M, 0, len(items))
		for _, raw := range items {
			item, valid := raw.(map[string]any)
			value, label := str(M(item), "id"), clean(str(M(item), "name"))
			if !valid || !(sourceID.MatchString(value) || strings.HasPrefix(value, "~") && sourceID.MatchString(value[1:])) || len(value) > 100 || label == "" || len([]rune(label)) > 200 || seen[value] {
				fail(502, "Invalid plugin catalog")
			}
			seen[value] = true
			cleanItems = append(cleanItems, M{"id": value, "name": label})
		}
		return M{"items": cleanItems}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/configure:start", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		row := q.one("SELECT is_template FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		if boolean(row, "is_template") {
			fail(409, "Настройте источник этого плагина")
		}
		q.exec("UPDATE plugin_installations SET configuration_completed_at=NULL,enabled=false,runtime_state='STOPPED',updated_at=now() WHERE id=$1", id)
		q.exec("UPDATE communication_sources SET enabled=false WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)", id)
		q.disableResourceRules(id)
		q.exec("DELETE FROM plugin_document_scans WHERE plugin_id=$1", id)
		return M{"id": id}
	})
	s.route("POST /api/v1/admin/plugins/{plugin}/configure:complete", true, func(q *request) any {
		id := q.r.PathValue("plugin")
		row := q.one("SELECT package_manifest,is_template,is_adapter,adapter_id FROM plugin_installations WHERE id=$1 FOR UPDATE", id)
		q.pluginSourceReady(id)
		if boolean(row, "is_template") || !s.pluginConfigurationReady(id, pluginEditableManifest(row)) {
			fail(422, "Заполните обязательные поля и завершите выбранный способ авторизации")
		}
		q.resolvedResourceRules(id, obj(row, "package_manifest"))
		if conflicts := q.activateResourceRules(id, obj(row, "package_manifest"), false); len(conflicts) > 0 {
			fail(409, "Адрес уже обслуживается другим источником. Отключите его перед завершением настройки.")
		}
		q.exec("UPDATE plugin_installations SET configuration_completed_at=now(),enabled=true,updated_at=now() WHERE id=$1", id)
		q.exec("UPDATE communication_sources SET enabled=true WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)", id)
		return M{"id": id, "configuration_complete": true, "enabled": true}
	})
}
