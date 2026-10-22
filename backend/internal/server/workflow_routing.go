package server

import (
	"strings"
)

type workflowBinding struct {
	definition M
	graph      workflowGraph
	node       workflowNode
}

// Object types are stable API identities; labels belong to the editor.
var workflowObjectLabels = M{
	"any": "Любой объект", "event": "Событие", "thread": "Переписка", "email": "Письмо", "message": "Сообщение", "meeting_transcript": "Расшифровка встречи",
	"meeting_invitation": "Приглашение на встречу", "external_task": "Внешняя задача",
	"meeting_result": "Результаты встречи", "merge_request": "MR", "task": "Задача",
	"assignment": "Поручение", "meeting": "Встреча", "meeting_mail": "Исходящее письмо",
	"document": "Документ", "chat": "Запрос к архиву", "focused_tasks": "Уточнение задач",
	"thread_topics": "Темы переписки", "meeting_context": "Контекст встречи",
}

func workflowObjectType(kind string) string {
	switch kind {
	case "result", "meeting_result.created":
		return "meeting_result"
	case "document.index_requested":
		return "document"
	case "chat.requested":
		return "chat"
	case "task_extraction.requested":
		return "focused_tasks"
	case "thread_topics.requested":
		return "thread_topics"
	case "meeting_context.requested":
		return "meeting_context"
	case "mr", "MR":
		return "merge_request"
	}
	return strings.TrimSuffix(kind, ".created")
}
func workflowTriggerTypes(n workflowNode) []string {
	if types := stringsArray(n.Parameters["object_types"]); len(types) > 0 {
		return types
	}
	if t := str(n.Parameters, "object_type"); t != "" {
		return []string{workflowObjectType(t)}
	}
	// Compatibility with unpublished and previously saved event bindings.
	out := []string{}
	for _, t := range stringsArray(n.Parameters["event_types"]) {
		out = append(out, workflowObjectType(t))
	}
	return out
}
func workflowMatches(n workflowNode, kind, source string) bool {
	if boolean(n.Settings, "manual_only") || len(obj(n.Parameters, "action")) > 0 {
		return false
	}
	match := false
	for _, t := range workflowTriggerTypes(n) {
		match = match || t == "any" || t == workflowObjectType(kind)
	}
	if !match {
		return false
	}
	sources := stringsArray(n.Parameters["source_ids"])
	if len(sources) == 0 {
		return true
	}
	for _, id := range sources {
		if id == source {
			return true
		}
	}
	return false
}
func (q *request) workflowBindings(kind, source string, aliases ...string) []workflowBinding {
	bindings := []workflowBinding{}
	fallback := []workflowBinding{}
	providers := map[string]bool{}
	for _, p := range q.workflowProviderRows(`SELECT p.id FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.enabled AND s.enabled AND NOT p.is_template AND NOT s.configuration_deleted`) {
		providers[str(p, "id")] = true
	}
	for _, d := range q.wfRows(`SELECT d.*,v.graph FROM wf_definitions d JOIN wf_versions v ON v.definition_id=d.id AND v.version=d.published_version WHERE d.enabled AND d.deleted_at IS NULL ORDER BY d.id FOR KEY SHARE OF d`) {
		if owner := str(d, "owner_plugin_id"); owner != "" && !providers[owner] {
			continue
		}
		g := workflowDecode(d["graph"])
		for _, n := range g.Nodes {
			matched := workflowMatches(n, kind, source)
			for _, alias := range aliases {
				matched = matched || workflowMatches(n, kind, alias)
			}
			if n.Type == "core.trigger" && matched {
				binding := workflowBinding{definition: d, graph: g, node: n}
				if boolean(d, "fallback") {
					fallback = append(fallback, binding)
				} else {
					bindings = append(bindings, binding)
				}
				break // One occurrence starts each process once, even if inputs overlap.
			}
		}
	}
	if len(bindings) == 0 && !strings.HasSuffix(kind, ".requested") && kind != "document.index_requested" {
		return fallback
	}
	return bindings
}
func (q *request) workflowCheckBindings(id string, g workflowGraph) {
	// Several processes are intentionally bound to the same object type.
	q.validateWorkflow(g)
}
func (q *request) workflowPin(g workflowGraph) workflowGraph {
	catalog := map[string]M{}
	for _, c := range q.workflowCatalog() {
		catalog[str(c, "id")] = c
	}
	for i := range g.Nodes {
		if len(g.Nodes[i].Component) == 0 {
			componentID := g.Nodes[i].Type
			if componentID == "core.publish" {
				componentID = str(g.Nodes[i].Parameters, "component")
			}
			g.Nodes[i].Component = workflowClone(catalog[componentID])
			if componentID == "core.confluence.publish" {
				g.Nodes[i].Component["target"] = q.workflowConfluenceTarget(g.Nodes[i])
			}
			if componentID == "core.optional" {
				g.Nodes[i].Component["target"] = q.workflowOptionalTarget(g.Nodes[i])
			}
		}
		if g.Nodes[i].Type == "core.optional" && len(obj(g.Nodes[i].Component, "target")) == 0 {
			g.Nodes[i].Component["target"] = q.workflowOptionalTarget(g.Nodes[i])
		}
	}
	return g
}

// Provider packages can change without changing the declared process contract.
// Only new root runs resolve compatible provider pins again; existing runs and
// child runs retain their immutable snapshots.
func (q *request) workflowNewRunPins(g workflowGraph) workflowGraph {
	g = workflowDecode(workflowMap(g))
	catalog := map[string]M{}
	for _, c := range q.workflowCatalog() {
		catalog[str(c, "id")] = c
	}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Type == "core.loop" {
			n.Parameters["body"] = q.workflowNewRunPins(workflowDecode(n.Parameters["body"]))
		}
		id, version := n.Type, n.TypeVersion
		if id == "core.publish" {
			id = str(n.Parameters, "component")
			version = int(num(n.Component, "version"))
		}
		if c := catalog[id]; c != nil && int(num(c, "version")) == version {
			n.Component = nil
		}
	}
	return q.workflowPin(g)
}
