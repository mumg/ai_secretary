package server

import "encoding/json"

func workflowFallbackGraph() workflowGraph {
	g := workflowLegacyFallbackGraph()
	g.Nodes[1].Parameters["code"] = `const object = envelope.original || {};
const kind = String(envelope.source.object_type || envelope.source.kind || "").replace(/\.created$/, "");
context.base_create_task = !["task", "assignment", "meeting", "meeting_result"].includes(kind);
context.base_title = String(envelope.title || object.subject || object.title || "Объект без обработчика").slice(0, 500);
context.description = String(object.content || object.body || object.summary || object.description || "");
if (!context.source_event_id) context.source_event_id = object.source_event_id || (object.event_type && object.id) || null;`
	return g
}

// Retained for identifying executions of the former supplier template.
func workflowLegacyFallbackGraph() workflowGraph {
	g := workflowLinear([]string{"core.trigger", "core.javascript", "core.condition", "core.create_task", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "any"}
	g.Nodes[1].Name = "Подготовить необработанный объект"
	g.Nodes[1].Parameters = M{"code": `const object = envelope.original || {};
const kind = String(envelope.source.object_type || envelope.source.kind || "").replace(/\.created$/, "");
context.base_create_task = !["task", "assignment"].includes(kind);
context.base_title = String(envelope.title || object.subject || object.title || "Объект без обработчика").slice(0, 500);
context.description = String(object.content || object.body || object.summary || object.description || "");
if (!context.source_event_id && object.event_type && object.id) context.source_event_id = object.id;`}
	g.Nodes[2].Parameters = M{"path": "context.base_create_task", "operator": "equals", "value": true}
	g.Connections[g.Nodes[2].ID]["main"] = append(g.Connections[g.Nodes[2].ID]["main"], []workflowConnection{{Node: g.Nodes[4].ID, Type: "main"}})
	g.Nodes[3].Parameters = M{"title": "=context.base_title", "description": "=context.description", "source_event_id": "=context.source_event_id", "reuse_source_task": true, "status": "NEW", "priority": "NORMAL"}
	return g
}

func (q *request) workflowMigrateFallbackProcess() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-package-processes-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,builtin,fallback) VALUES('builtin.unhandled_object','Базовая обработка объекта','Создаёт задачу, если нет подходящего активного процесса',$1,1,true,true) ON CONFLICT DO NOTHING`, workflowJSON(workflowFallbackGraph()))
	q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id='builtin.unhandled_object' ON CONFLICT DO NOTHING`)
	// Keep all revisions and execution snapshots of the old unconditional MR
	// process. It no longer subscribes beside user/package processes.
	q.wfExec(`UPDATE wf_definitions SET enabled=false,updated_at=now() WHERE id='builtin.optional_mr'`)
	for _, p := range q.workflowProviderRows(`SELECT id,package_manifest FROM plugin_installations WHERE package_manifest->'workflow_definitions' IS NOT NULL AND NOT is_template AND NOT is_adapter`) {
		var manifest pluginManifest
		check(json.Unmarshal(workflowJSON(p["package_manifest"]), &manifest))
		q.workflowInstallPackageDefinitions(str(p, "id"), manifest.WorkflowDefinitions, manifest.Version)
	}
}

func (q *request) workflowInstallPackageDefinitions(owner string, definitions []pluginWorkflowDefinition, versions ...string) {
	version := ""
	if len(versions) > 0 {
		version = versions[0]
	} else if rows := q.workflowProviderRows(`SELECT package_version FROM plugin_installations WHERE id=$1`, owner); len(rows) > 0 {
		version = str(rows[0], "package_version")
	}
	for _, process := range definitions {
		q.validateWorkflow(process.Graph)
		q.workflowSyncDefinition("package."+owner+"."+process.ID, process.Name, process.Description, process.Graph, version, owner, false, false)
	}
}

func (q *request) workflowActivatePackageProcesses(manifest pluginManifest) {
	if len(manifest.WorkflowDefinitions) == 0 {
		return
	}
	if manifest.Kind == "workflow" {
		q.exec(`UPDATE plugin_installations SET enabled=true,configuration_completed_at=coalesce(configuration_completed_at,now()),updated_at=now() WHERE id=$1`, manifest.ID)
		q.exec(`UPDATE communication_sources SET enabled=true,configuration_deleted=false,updated_at=now() WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)`, manifest.ID)
	}
	q.workflowSeed()
	q.workflowInstallPackageDefinitions(manifest.ID, manifest.WorkflowDefinitions, manifest.Version)

}
