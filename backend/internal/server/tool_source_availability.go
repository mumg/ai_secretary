package server

import "strings"

// The human workflow palette also contains unconfigured draft components.
// Model-facing catalogs must instead describe capabilities that can run with
// the current connections. Recompute this view so discovery and saved contracts
// cannot resurrect an integration after its last source is disconnected.
func (q *request) workflowAvailableCatalog() []M {
	catalog := q.workflowCatalog()
	confluence := false
	for _, c := range catalog {
		if c["package_id"] == "confluence_resources" && strings.HasSuffix(str(c, "id"), ":publish_page") {
			confluence = true
		}
	}
	exchange := len(q.calendarSources()) > 0
	available := map[string]M{}
	functions := false
	for _, c := range catalog {
		id := str(c, "id")
		if id == "core.confluence.publish" && !confluence || (id == "core.send_mail" || strings.HasPrefix(id, "core.calendar.")) && !exchange {
			continue
		}
		available[id] = c
		functions = functions || strings.HasPrefix(id, "function:")
	}
	if functions {
		graphs := map[string]workflowGraph{}
		for _, row := range q.wfRows(`SELECT d.id,v.graph FROM wf_definitions d JOIN wf_versions v ON v.definition_id=d.id AND v.version=d.published_version WHERE d.callable AND d.deleted_at IS NULL`) {
			graphs["function:"+str(row, "id")] = workflowDecode(row["graph"])
		}
		for id, graph := range graphs {
			if !workflowGraphSourcesAvailable(graph, available, graphs, map[string]bool{id: true}, 0) {
				delete(available, id)
			}
		}
	}
	items := []M{}
	for _, c := range catalog {
		if available[str(c, "id")] != nil {
			items = append(items, c)
		}
	}
	return items
}

func workflowGraphSourcesAvailable(graph workflowGraph, available map[string]M, functions map[string]workflowGraph, visiting map[string]bool, depth int) bool {
	if depth > 16 {
		return false
	}
	for _, node := range graph.Nodes {
		if node.Type == "core.optional" { // Absence is part of this node's contract.
			continue
		}
		if available[node.Type] == nil {
			return false
		}
		if strings.HasPrefix(node.Type, "function:") {
			if visiting[node.Type] {
				return false
			}
			visiting[node.Type] = true
			ready := workflowGraphSourcesAvailable(functions[node.Type], available, functions, visiting, depth+1)
			delete(visiting, node.Type)
			if !ready {
				return false
			}
		}
		if node.Type == "core.loop" && !workflowGraphSourcesAvailable(workflowDecode(node.Parameters["body"]), available, functions, visiting, depth+1) {
			return false
		}
		if node.Type == "core.confluence.publish" {
			if id := str(node.Parameters, "plugin_id"); id != "" && !strings.HasPrefix(id, "=") && available[id+":publish_page"] == nil {
				return false
			}
		}
		if node.Type == "core.publish" {
			if id := str(node.Parameters, "component"); id != "" && !strings.HasPrefix(id, "=") && available[id] == nil {
				return false
			}
		}
		if node.Type == "core.chat_program" {
			for _, d := range workflowRecords(obj(node.Parameters, "plan")["declarations"]) {
				if id := str(d, "tool_id"); id != "" && available[id] == nil {
					return false
				}
			}
		}
	}
	return true
}
