package server

import "strings"

// This is a description of the product, not a grant of access to its tools.
func (q *request) chatApplicationInfo() M {
	return M{
		"name": "AI Секретарь", "version": q.server.Version,
		"purpose": "Помощник по рабочим сообщениям, встречам, задачам, поручениям и знаниям пользователя.",
		"features": []string{
			"Ответы по доступному архиву и базе знаний со ссылками на исходники; анализ и резюме сообщений, переписок и встреч.",
			"Работа с прикреплёнными файлами и большими материалами частями; история разговора, рабочий контекст и автоматическая компактификация.",
			"Приватная память текущего чата: решения и договорённости с источниками, смысловой и текстовый поиск внутри разговора; удаляется вместе с чатом.",
			"Долговременная память: сохранение, поиск, чтение, удаление выбранных знаний и очистка всей общей памяти по явной просьбе пользователя; память пространств сохраняется при очистке общей.",
			"Задачи, поручения и настраиваемые процессы; фактическое выполнение зависит от текущих инструментов и подключений.",
			"Плагины и MCP расширяют инструменты и источники; навыки задают методику и могут требовать отдельные инструменты.",
		},
		"capability_reader": "application.capabilities",
		"limitations":       "Наличие функции приложения не подтверждает настройку источника, доступ к данным или успешность действия. Текущие инструменты проверяются каталогом; отсутствующий плагин или навык не считается установленным. Инструкции навыка применяются только после чтения.",
	}
}

// Pages use explicit SELECT projections: no credentials, source contents,
// plugin settings or skill instructions enter the capability inventory.
func (q *request) chatCapabilities(section string, offset, limit int) M {
	if offset < 0 || offset > 100000 || limit < 1 || limit > 20 {
		fail(422, "Некорректная страница возможностей")
	}
	items := []M{}
	switch section {
	case "tools":
		for _, tool := range q.toolCatalog() {
			item := pick(tool, "id", "name", "description", "side_effects", "source_label")
			item["id"] = toolPublicID(str(tool, "id"))
			items = append(items, item)
		}
	case "plugins":
		catalog := q.toolCatalog()
		plugins := q.rows(`SELECT p.id,p.package_id,coalesce(s.label,p.package_manifest->>'label',p.id) AS label,p.package_manifest->>'description' AS description,p.package_manifest->>'kind' AS kind,p.package_version,p.enabled,p.is_template,p.is_adapter,p.configuration_completed_at IS NOT NULL AS configured,jsonb_array_length(coalesce(p.package_manifest::jsonb->'configuration_steps','[]'::jsonb))>0 AS configuration_required,s.id IS NOT NULL AND (` + dataSourceFilter + `) AS has_source,coalesce(s.enabled,false) AND NOT coalesce(s.configuration_deleted,false) AS source_enabled FROM plugin_installations p LEFT JOIN communication_sources s ON s.id=p.source_id ORDER BY p.id`)
		connectionCounts, enabledCounts := map[string]int{}, map[string]int{}
		for _, plugin := range plugins {
			if !boolean(plugin, "is_template") && !boolean(plugin, "is_adapter") && boolean(plugin, "has_source") {
				packageID := str(plugin, "package_id")
				connectionCounts[packageID]++
				if boolean(plugin, "enabled") && boolean(plugin, "source_enabled") {
					enabledCounts[packageID]++
				}
			}
		}
		for _, plugin := range plugins {
			tools := []M{}
			for _, tool := range catalog {
				if strings.HasPrefix(str(tool, "id"), str(plugin, "id")+":") {
					tools = append(tools, pick(tool, "id", "name"))
				}
			}
			plugin["available_tool_count"] = len(tools)
			if !boolean(plugin, "configuration_required") {
				// A local file tool can operate without a source or setup wizard.
				plugin["configured"] = true
			}
			// Full contracts and long lists remain in the paged tools section.
			plugin["tool_examples"] = tools[:min(3, len(tools))]
			plugin["record_type"] = "plugin"
			if boolean(plugin, "is_template") {
				plugin["record_type"] = "package"
				plugin["connection_count"] = connectionCounts[str(plugin, "id")]
				plugin["enabled_connection_count"] = enabledCounts[str(plugin, "id")]
				// A package template is installed, not enabled/disabled as a connection.
				for _, key := range []string{"enabled", "source_enabled", "configured", "configuration_required"} {
					delete(plugin, key)
				}
				plugin["has_source"] = false
			} else if boolean(plugin, "is_adapter") {
				plugin["record_type"] = "adapter"
			} else if boolean(plugin, "has_source") {
				plugin["record_type"] = "connection"
			}
			items = append(items, plugin)
		}
	case "skills":
		for _, skill := range q.rows(`SELECT id,description,enabled,requirements FROM installed_skills ORDER BY id`) {
			dependencies := q.skillDependencies(obj(skill, "requirements"))
			skill["tools_available"] = boolean(dependencies, "available")
			skill["missing_tools"] = dependencies["missing_tools"]
			delete(skill, "requirements")
			items = append(items, skill)
		}
	case "sources":
		items = q.rows(`SELECT source_type AS kind,count(*) AS configured_count,count(*) FILTER(WHERE enabled) AS enabled_count FROM communication_sources s WHERE ` + dataSourceFilter + ` GROUP BY source_type ORDER BY source_type`)
	default:
		fail(422, "Неизвестный раздел возможностей")
	}
	total := len(items)
	start := min(offset, total)
	end := min(start+limit, total)
	result := M{"section": section, "items": items[start:end], "total": total, "has_more": end < total, "next_offset": nil}
	if end < total {
		result["next_offset"] = end
	}
	return result
}
