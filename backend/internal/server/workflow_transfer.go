package server

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
)

func unmarshalWorkflowJSON(data []byte, target any) {
	if json.Unmarshal(data, target) != nil {
		fail(422, "Некорректная структура workflow")
	}
}
func workflowNodeBindings(n *workflowNode, transform func(string, any) any) {
	body, hasBody := n.Parameters["body"]
	if n.Type == "core.loop" {
		delete(n.Parameters, "body")
	}
	n.Parameters = workflowTransformBindings(n.Parameters, transform).(M)
	if n.Type == "core.loop" && hasBody {
		n.Parameters["body"] = body
	}
}

// The portable graph contains aliases only; executable component snapshots,
// installation IDs, credentials, execution data and activation are never copied.
func workflowMapTransferGraph(g workflowGraph, visit func(*workflowNode), depth int) workflowGraph {
	if depth > 16 {
		fail(422, "Слишком глубокая вложенность workflow")
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		n.Component = nil
		visit(n)
		if n.Type == "core.loop" {
			n.Parameters["body"] = workflowMapTransferGraph(workflowDecode(n.Parameters["body"]), visit, depth+1)
		}
	}
	return g
}
func workflowTransferHasSecrets(value any) bool {
	switch v := value.(type) {
	case M:
		for k, x := range v {
			switch strings.ToLower(k) {
			case "password", "secret", "api_token", "access_token", "refresh_token", "api_key", "authorization", "credential", "cookie", "secret_encrypted":
				return true
			}
			if workflowTransferHasSecrets(x) {
				return true
			}
		}
	case map[string]any:
		return workflowTransferHasSecrets(M(v))
	case []any:
		for _, x := range v {
			if workflowTransferHasSecrets(x) {
				return true
			}
		}
	}
	return false
}
func workflowTransformBindings(value any, transform func(string, any) any) any {
	switch v := value.(type) {
	case M:
		if len(v) == 1 && v["$binding"] != nil {
			return transform("$binding", v["$binding"])
		}
		keys := []string{}
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			x := v[key]
			switch key {
			case "source_id", "plugin_id":
				v[key] = transform(key, x)
			case "source_ids":
				values := []any{}
				checkJSON := workflowJSON(x)
				if string(checkJSON) != "null" {
					var raw []any
					unmarshalWorkflowJSON(checkJSON, &raw)
					for _, id := range raw {
						values = append(values, transform("source_id", id))
					}
				}
				v[key] = values
			default:
				v[key] = workflowTransformBindings(x, transform)
			}
		}
		return v
	case map[string]any:
		return workflowTransformBindings(M(v), transform)
	case []any:
		for i, x := range v {
			v[i] = workflowTransformBindings(x, transform)
		}
		return v
	default:
		return value
	}
}
func (q *request) workflowExport(definition M) M {
	graph := workflowActionEditorGraph(workflowDecode(definition["draft"]))
	plugins, bindings := []M{}, []M{}
	dependencies, refs := map[string]string{}, map[string]string{}
	catalog := map[string]M{}
	for _, c := range q.workflowCatalog() {
		catalog[str(c, "id")] = c
	}
	exportComponent := func(componentID string) string {
		component := catalog[componentID]
		if component == nil {
			fail(422, "Компонент недоступен для экспорта: "+componentID)
		}
		if boolean(component, "builtin") {
			return componentID
		}
		if alias := dependencies[componentID]; alias != "" {
			return "plugin:" + alias
		}
		instance := q.one(`SELECT package_id,capability_id,package_version FROM plugin_installations WHERE id=$1`, component["plugin_id"])
		if str(instance, "package_id") == "" {
			fail(422, "Для переноса компонента нужен установленный пакет плагина")
		}
		alias := fmt.Sprintf("component-%d", len(plugins)+1)
		dependencies[componentID] = alias
		plugins = append(plugins, M{"id": alias, "package_id": instance["package_id"], "capability_id": str(instance, "capability_id"), "package_version": str(instance, "package_version"), "component_id": strings.TrimPrefix(componentID, str(component, "plugin_id")+":"), "component_version": component["version"]})
		return "plugin:" + alias
	}
	graph = workflowMapTransferGraph(graph, func(n *workflowNode) {
		n.Type = exportComponent(n.Type)
		if n.Type == "core.publish" {
			n.Parameters["component"] = exportComponent(str(n.Parameters, "component"))
		}
		workflowNodeBindings(n, func(kind string, value any) any {
			id, ok := value.(string)
			if !ok || id == "" || id == "application" || strings.HasPrefix(id, "=") {
				return value
			}
			key := kind + ":" + id
			if alias := refs[key]; alias != "" {
				return M{"$binding": alias}
			}
			var row M
			if kind == "plugin_id" {
				row = q.one(`SELECT 'plugin' AS kind,CASE WHEN is_adapter THEN 'adapter' ELSE '' END AS source_type,coalesce(package_id,'') AS package_id,coalesce(capability_id,'') AS capability_id FROM plugin_installations WHERE id=$1 AND NOT is_template`, id)
			} else {
				row = q.one(`SELECT 'source' AS kind,s.source_type,coalesce(p.package_id,'') AS package_id,coalesce(p.capability_id,'') AS capability_id FROM communication_sources s LEFT JOIN plugin_installations p ON p.source_id=s.id WHERE s.id=$1`, id)
			}
			alias := fmt.Sprintf("binding-%d", len(bindings)+1)
			refs[key] = alias
			row["id"] = alias
			bindings = append(bindings, row)
			return M{"$binding": alias}
		})
		if n.Type == "builtin.mr_review" {
			delete(n.Parameters, "digest")
		}
	}, 0)
	pack := M{"format": "improver.workflow", "format_version": 1, "workflow": M{"name": definition["name"], "description": definition["description"], "graph": graph}, "plugins": plugins, "bindings": bindings}
	if workflowTransferHasSecrets(workflowMap(graph)) {
		fail(422, "Удалите секреты из параметров графа перед экспортом; используйте настроенные подключения")
	}
	return pack
}
func workflowImportValidate(q *request, g workflowGraph) (message string) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(apiError); ok && e.Status < 500 {
				message = e.Detail
			} else {
				panic(v)
			}
		}
	}()
	q.validateWorkflow(g)
	return ""
}
func (q *request) workflowImportCheck(pack, mapping M) (M, workflowGraph) {
	schema := M{}
	unmarshalWorkflowJSON(contracts.WorkflowTransferSchema, &schema)
	if len(workflowJSON(pack)) > 2<<20 || !workflowValidateSchema(schema, pack) {
		fail(422, "Неверный формат переноса workflow или неподдерживаемая версия")
	}
	if workflowTransferHasSecrets(obj(obj(pack, "workflow"), "graph")) {
		fail(422, "Файл содержит секретные поля; используйте привязки к подключениям")
	}
	issues := []string{}
	pluginReports, bindingReports := []M{}, []M{}
	pluginMap, sourceMap := obj(mapping, "plugins"), obj(mapping, "bindings")
	if pluginMap == nil {
		pluginMap = M{}
	}
	if sourceMap == nil {
		sourceMap = M{}
	}
	instances := q.rows(`SELECT id,package_id,capability_id FROM plugin_installations WHERE enabled AND NOT is_template AND NOT is_adapter`)
	catalog := q.workflowCatalog()
	componentByID := map[string]M{}
	for _, c := range catalog {
		componentByID[str(c, "id")] = c
	}
	aliases := map[string]bool{}
	dependencyAliases := map[string]bool{}
	bindingAliases := map[string]bool{}
	for _, dep := range workflowRecords(pack["plugins"]) {
		alias := str(dep, "id")
		if aliases[alias] {
			fail(422, "Повтор идентификатора зависимости")
		}
		aliases[alias] = true
		dependencyAliases[alias] = true
		candidates := []M{}
		for _, instance := range instances {
			if instance["package_id"] != dep["package_id"] || str(instance, "capability_id") != str(dep, "capability_id") {
				continue
			}
			id := str(instance, "id") + ":" + str(dep, "component_id")
			c := componentByID[id]
			if c != nil && num(c, "version") == num(dep, "component_version") {
				candidates = append(candidates, M{"id": id, "label": id})
			}
		}
		selected := str(pluginMap, alias)
		if selected == "" && len(candidates) == 1 {
			selected = str(candidates[0], "id")
			pluginMap[alias] = selected
		}
		valid := false
		for _, c := range candidates {
			valid = valid || c["id"] == selected
		}
		if !valid {
			issues = append(issues, "Плагин "+str(dep, "package_id")+", компонент "+str(dep, "component_id")+": установите совместимую версию, включите и выберите подключение")
		}
		pluginReports = append(pluginReports, M{"dependency": dep, "candidates": candidates, "selected": selected})
	}
	sources := q.rows(`SELECT s.id,s.label,s.source_type,coalesce(p.package_id,'') AS package_id,coalesce(p.capability_id,'') AS capability_id,coalesce(p.id,'') AS plugin_id,coalesce(p.is_adapter,false) AS is_adapter FROM communication_sources s LEFT JOIN plugin_installations p ON p.source_id=s.id WHERE s.enabled AND (p.id IS NULL OR (p.enabled AND NOT p.is_template AND (NOT p.is_adapter OR p.configuration_completed_at IS NOT NULL)))`)
	for _, binding := range workflowRecords(pack["bindings"]) {
		alias := str(binding, "id")
		if aliases[alias] {
			fail(422, "Повтор идентификатора привязки")
		}
		aliases[alias] = true
		bindingAliases[alias] = true
		candidates := []M{}
		for _, source := range sources {
			if str(source, "package_id") != str(binding, "package_id") || str(source, "capability_id") != str(binding, "capability_id") {
				continue
			}
			id := str(source, "id")
			if binding["kind"] == "plugin" {
				if boolean(source, "is_adapter") != (binding["source_type"] == "adapter") {
					continue
				}
				id = str(source, "plugin_id")
				if id == "" {
					continue
				}
			} else if boolean(source, "is_adapter") || source["source_type"] != binding["source_type"] {
				continue
			}
			candidates = append(candidates, M{"id": id, "label": source["label"]})
		}
		selected := str(sourceMap, alias)
		if selected == "" && len(candidates) == 1 {
			selected = str(candidates[0], "id")
			sourceMap[alias] = selected
		}
		valid := false
		for _, c := range candidates {
			valid = valid || c["id"] == selected
		}
		if !valid {
			issues = append(issues, "Выберите локальное подключение для "+alias)
		}
		bindingReports = append(bindingReports, M{"binding": binding, "candidates": candidates, "selected": selected})
	}
	optionalReports := []M{}
	graph := workflowActionEditorGraph(workflowDecode(obj(pack, "workflow")["graph"]))
	graph = workflowMapTransferGraph(graph, func(n *workflowNode) {
		resolve := func(id string) string {
			if !strings.HasPrefix(id, "plugin:") {
				return id
			}
			alias := strings.TrimPrefix(id, "plugin:")
			if !dependencyAliases[alias] {
				issues = append(issues, "Неизвестная зависимость "+alias)
			}
			if v := str(pluginMap, alias); v != "" {
				return v
			}
			return id
		}
		n.Type = resolve(n.Type)
		if n.Type == "core.optional" {
			optionalReports = append(optionalReports, q.workflowOptionalReport(*n))
		}
		if n.Type == "core.publish" {
			n.Parameters["component"] = resolve(str(n.Parameters, "component"))
		}
		workflowNodeBindings(n, func(kind string, value any) any {
			var alias string
			if kind == "$binding" {
				alias, _ = value.(string)
			} else {
				m, ok := value.(map[string]any)
				if !ok {
					if t, ok := value.(M); ok {
						m = t
					}
				}
				alias = str(m, "$binding")
				if alias == "" {
					if id, ok := value.(string); ok && id != "" && id != "application" && !strings.HasPrefix(id, "=") {
						issues = append(issues, "Привязка подключения должна быть переносимой")
					}
					return value
				}
			}
			if !bindingAliases[alias] {
				issues = append(issues, "Неизвестная привязка "+alias)
			}
			if id := str(sourceMap, alias); id != "" {
				return id
			}
			return value
		})
		if n.Type == "builtin.mr_review" && str(n.Parameters, "plugin_id") != "" {
			n.Parameters["digest"] = q.one(`SELECT package_sha256 FROM plugin_installations WHERE id=$1`, n.Parameters["plugin_id"])["package_sha256"]
		}
	}, 0)
	if len(issues) == 0 {
		if issue := workflowImportValidate(q, graph); issue != "" {
			issues = append(issues, issue)
		}
	}
	return M{"ready": len(issues) == 0, "issues": issues, "plugins": pluginReports, "bindings": bindingReports, "optional_components": optionalReports, "mapping": M{"plugins": pluginMap, "bindings": sourceMap}}, graph
}
func (s *Server) workflowTransferRoutes() {
	s.route("GET /api/v1/admin/workflows/{workflow}/export", true, func(q *request) any {
		return q.workflowExport(q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, q.r.PathValue("workflow")))
	})
	s.route("POST /api/v1/admin/workflow-imports/check", true, func(q *request) any {
		b := q.body()
		report, _ := q.workflowImportCheck(obj(b, "package"), obj(b, "mapping"))
		return report
	})
	s.route("POST /api/v1/admin/workflow-imports", true, func(q *request) any {
		b := q.body()
		pack := obj(b, "package")
		report, graph := q.workflowImportCheck(pack, obj(b, "mapping"))
		if !boolean(report, "ready") {
			fail(422, strings.Join(stringsArray(report["issues"]), "; "))
		}
		metadata := obj(pack, "workflow")
		id := newID()
		q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,enabled) VALUES($1,$2,$3,$4,false)`, id, metadata["name"], str(metadata, "description"), workflowJSON(graph))
		q.status = 201
		return q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, id)
	})
}
