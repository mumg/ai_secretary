package server

import "fmt"

func (q *request) workflowBridgeMR(legacy M) M {
	plugin := q.one(`SELECT id,coalesce(package_id,id) AS package_id,coalesce(capability_id,'') AS capability_id,coalesce(package_manifest->>'label',id) AS label,package_sha256 FROM plugin_installations WHERE id=$1`, legacy["workflow_plugin_id"])
	id := "plugin." + str(plugin, "id")
	g := workflowLinear([]string{"core.trigger", "core.optional", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "merge_request"}
	g.Nodes[0].Settings = M{"manual_only": true}
	g.Nodes[1].Name = str(plugin, "label")
	g.Nodes[1].Parameters = M{"package_id": plugin["package_id"], "capability_id": plugin["capability_id"], "component_id": "builtin.mr_review", "component_version": 1, "config": M{}}
	q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,builtin) VALUES($1,$2,'Перенесённый workflow ревью изменений кода',$3,1,true) ON CONFLICT DO NOTHING`, id, plugin["label"], workflowJSON(g))
	q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1 ON CONFLICT DO NOTHING`, id)
	def := q.workflowDefinition(id)
	input := obj(legacy, "input")
	env := M{"date": legacy["created_at"], "source": M{"id": legacy["source_plugin_id"], "kind": "merge_request", "object_id": legacy["external_id"], "revision": legacy["revision"]}, "sender": nil, "participants": []any{}, "title": str(input, "title"), "original": input, "context": M{}}
	run := q.workflowStart(def, workflowDecode(def["graph"]), g.Nodes[0].ID, env, "legacy:"+str(legacy, "id"), "live", "merge_request", str(legacy, "external_id"), "", nil)
	q.wfExec(`UPDATE wf_runs SET legacy_run_id=$2 WHERE id=$1 AND legacy_run_id IS NULL`, run["id"], legacy["id"])
	return run
}
func (q *request) workflowMigrateExisting() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	// Existing completed communication events retain their results. Their next
	// explicit reanalysis is represented by a new journalled graph execution.
	for _, r := range q.rows(`SELECT * FROM workflow_runs ORDER BY created_at`) {
		q.workflowBridgeMR(r)
	}
	for _, pair := range []struct{ kind, table string }{{"task.created", "tasks"}, {"assignment.created", "delegations"}, {"meeting_mail.created", "meeting_result_mailings"}} {
		for _, object := range q.rows(fmt.Sprintf("SELECT * FROM %s", pair.table)) {
			q.workflowEmit(pair.kind, object)
		}
	}
}

// Retain edited graphs and immutable published history when replacing the old
// meeting-only palette element with ordinary JS and email nodes.
func workflowUpgradeMeetingMail(g workflowGraph) (workflowGraph, bool) {
	var template workflowGraph
	for _, d := range workflowBackgroundDefaults() {
		if d["id"] == "builtin.meeting_mail" {
			template = d["graph"].(workflowGraph)
		}
	}
	changed := false
	for i := 0; i < len(g.Nodes); i++ {
		n := g.Nodes[i]
		if n.Type != "builtin.meeting_mail.send" {
			continue
		}
		js, send := template.Nodes[2], template.Nodes[3]
		js.ID, js.Position = n.ID, n.Position
		send.ID = n.ID + "-mail"
		if len(send.ID) > 90 {
			send.ID = "mail-" + newID()
		}
		for {
			if _, exists := g.node(send.ID); !exists {
				break
			}
			send.ID += "-mail"
		}
		send.Position = []float64{n.Position[0] + 240, n.Position[1]}
		send.Settings = workflowNodeOptions(n)
		g.Nodes[i] = js
		g.Nodes = append(g.Nodes, send)
		g.Connections[send.ID] = g.Connections[n.ID]
		g.Connections[n.ID] = map[string][][]workflowConnection{"main": {{{Node: send.ID, Type: "main"}}}}
		changed = true
	}
	return g, changed
}
func (q *request) workflowMigrateMeetingMailDefinitions() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-generic-mail-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	for _, d := range q.wfRows(`SELECT * FROM wf_definitions`) {
		if g, changed := workflowUpgradeMeetingMail(workflowDecode(d["draft"])); changed {
			q.wfExec(`UPDATE wf_definitions SET draft=$2,draft_revision=draft_revision+1,updated_at=now() WHERE id=$1`, d["id"], workflowJSON(g))
		}
		if num(d, "published_version") > 0 {
			v := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
			if g, changed := workflowUpgradeMeetingMail(workflowDecode(v["graph"])); changed {
				next := int(num(q.wfOne(`SELECT max(version) AS version FROM wf_versions WHERE definition_id=$1`, d["id"]), "version")) + 1
				q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,$2,$3)`, d["id"], next, workflowJSON(g))
				q.wfExec(`UPDATE wf_definitions SET published_version=$2,updated_at=now() WHERE id=$1`, d["id"], next)
			}
		}
	}
}
