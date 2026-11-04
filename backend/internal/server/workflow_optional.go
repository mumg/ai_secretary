package server

import (
	"github.com/mumg/ai_secretary/backend/internal/store"
	"strings"
)

// Package identities remain portable even when their provider is not installed.
// Only absence is optional: ambiguous providers and changed pins are errors.
func (q *request) workflowProviderRows(sql string, args ...any) []M {
	if q.workflowRoot != "" {
		for _, table := range []string{"plugin_installations", "communication_sources"} {
			sql = strings.ReplaceAll(sql, table, store.Quote(q.workflowRoot)+"."+table)
		}
	}
	return q.rows(sql, args...)
}
func (q *request) workflowOptionalTarget(n workflowNode) M {
	p := n.Parameters
	providers := q.workflowProviderRows(`SELECT p.id,p.package_sha256,p.package_manifest->>'kind' AS kind FROM plugin_installations p LEFT JOIN communication_sources s ON s.id=p.source_id WHERE coalesce(p.package_id,p.id)=$1 AND coalesce(p.capability_id,'')=$2 AND p.enabled AND ((p.source_id IS NULL AND p.package_manifest->>'kind'='tools') OR (s.enabled AND NOT s.configuration_deleted)) AND NOT p.is_template AND NOT p.is_adapter AND p.permissions ? 'workflow.execute'`, p["package_id"], str(p, "capability_id"))
	version := int(num(p, "component_version"))
	if version == 0 {
		version = 1
	}
	matches := []M{}
	catalog := q.workflowCatalog()
	for _, provider := range providers {
		if p["component_id"] == "builtin.mr_review" {
			if provider["kind"] != "workflow" {
				continue
			}
			if version != 1 {
				fail(422, "Unsupported MR component version")
			}
			matches = append(matches, M{"id": "builtin.mr_review", "version": 1, "plugin_id": provider["id"], "digest": provider["package_sha256"], "outputs": []string{"Далее"}})
			continue
		}
		for _, c := range catalog {
			if c["id"] == str(provider, "id")+":"+str(p, "component_id") {
				if int(num(c, "version")) != version {
					fail(422, "Optional component version is incompatible")
				}
				matches = append(matches, c)
			}
		}
	}
	if len(matches) > 1 {
		fail(422, "Several enabled providers match the optional component; select a unique package capability")
	}
	if len(matches) == 0 {
		return nil
	}
	return workflowClone(matches[0])
}
func (q *request) workflowValidateOptional(n workflowNode) {
	if strings.TrimSpace(str(n.Parameters, "package_id")) == "" || strings.TrimSpace(str(n.Parameters, "component_id")) == "" {
		fail(422, "Choose the optional package and component")
	}
	if target := q.workflowOptionalTarget(n); target != nil && target["id"] != "builtin.mr_review" {
		if len(stringsArray(target["outputs"])) != 1 {
			fail(422, "An optional call requires a component with one continuation output")
		}
		if !workflowValidateSchema(obj(target, "parameters_schema"), obj(n.Parameters, "config")) {
			fail(422, "Optional component parameters do not match its schema")
		}
	}
}
func workflowEffectiveComponent(n workflowNode) M {
	if n.Type == "core.optional" || n.Type == "core.confluence.publish" {
		return obj(n.Component, "target")
	}
	return n.Component
}
func (q *request) workflowOptional(n workflowNode, env, step, run M) (string, []int) {
	target := obj(n.Component, "target")
	current := q.workflowOptionalTarget(n)
	if len(target) == 0 || current == nil {
		reason := "provider_unavailable"
		if len(target) == 0 {
			reason = "unavailable_at_start"
		}
		q.wfHistory(run["id"], step["id"], n.ID, "optional_skipped", M{"reason": reason, "package_id": n.Parameters["package_id"], "component_id": n.Parameters["component_id"]})
		g := workflowDecode(run["graph"])
		if ports := g.ports(n.ID); len(ports) > 1 && len(ports[1]) > 0 {
			return "COMPLETED", []int{1}
		}
		return "COMPLETED", []int{0}
	}
	if current["id"] != target["id"] || current["digest"] != target["digest"] {
		fail(409, "The pinned optional component changed; restart with the current version")
	}
	if target["id"] == "builtin.mr_review" {
		return q.workflowOptionalMR(n, env, step, run, target)
	}
	q.workflowValidateOptional(n)
	delegated := n
	delegated.Type = str(target, "id")
	delegated.Component = target
	delegated.Parameters = obj(n.Parameters, "config")
	return q.workflowPluginNode(delegated, env, step, run, delegated.Type)
}
func (q *request) workflowOptionalMR(n workflowNode, env, step, run, target M) (string, []int) {
	if run["mode"] == "simulation" {
		obj(env, "context")["simulated_action"] = M{"component": "builtin.mr_review", "package_id": n.Parameters["package_id"], "performed": false}
		return "COMPLETED", []int{0}
	}
	if run["legacy_run_id"] == nil {
		source := obj(env, "source")
		if str(source, "kind") != "merge_request" {
			fail(422, "Select a merge-request workflow event")
		}
		q.one(`SELECT id FROM communication_events WHERE source_id=(SELECT source_id FROM plugin_installations WHERE id=$1) AND external_id=$2 AND event_type='external_task'`, source["id"], source["object_id"])
		q.exec(`UPDATE workflow_runs SET state='STALE',lease_token=NULL,updated_at=now() WHERE source_plugin_id=$1 AND external_id=$2 AND workflow_plugin_id=$3 AND revision<>$4 AND state IN ('PENDING','RUNNING','WAITING_REVIEW')`, source["id"], source["object_id"], target["plugin_id"], source["revision"])
		q.exec(`INSERT INTO workflow_runs(id,source_plugin_id,workflow_plugin_id,workflow_digest,external_id,revision,input) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(source_plugin_id,workflow_plugin_id,external_id,revision) DO NOTHING`, newID(), source["id"], target["plugin_id"], target["digest"], source["object_id"], source["revision"], workflowJSON(env["original"]))
		legacy := q.one(`SELECT * FROM workflow_runs WHERE source_plugin_id=$1 AND workflow_plugin_id=$2 AND external_id=$3 AND revision=$4`, source["id"], target["plugin_id"], source["object_id"], source["revision"])
		run["legacy_run_id"] = legacy["id"]
		q.wfExec(`UPDATE wf_runs SET legacy_run_id=$2 WHERE id=$1`, run["id"], legacy["id"])
	}
	q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(M{"kind": "optional_mr", "plugin_id": target["plugin_id"], "digest": target["digest"]}))
	delegated := n
	delegated.Type = "builtin.mr_review"
	return q.workflowExecuteNode(delegated, env, step, run)
}
func (q *request) workflowSubmitOptionalMR(plugin, b M) M {
	if str(b, "workflow_id") != "mr_review_workflow" && str(b, "workflow_id") != "mr_request_workflow" {
		fail(422, "Optional legacy submission supports the MR workflow; use a declared component for other packages")
	}
	event := q.one(`SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2 AND event_type='external_task'`, plugin["source_id"], b["external_id"])
	q.workflowSeed()
	q.exec(`UPDATE workflow_runs SET state='STALE',lease_token=NULL,updated_at=now() WHERE source_plugin_id=$1 AND external_id=$2 AND revision<>$3 AND state IN ('PENDING','RUNNING','WAITING_REVIEW')`, plugin["id"], b["external_id"], b["revision"])
	input := obj(b, "input")
	env := M{"date": q.one(`SELECT now() AS value`)["value"], "source": M{"id": plugin["id"], "kind": "merge_request", "object_type": "merge_request", "connection_id": plugin["source_id"], "object_id": b["external_id"], "revision": b["revision"]}, "sender": nil, "participants": []any{}, "title": str(input, "title"), "original": input, "context": M{"source_event_id": event["id"]}}
	// Invalidate older requests before an optional provider has a chance to dispatch.
	for _, old := range q.wfRows(`SELECT id FROM wf_runs WHERE object_type='merge_request' AND input->'source'->>'id'=$1 AND object_id=$2 AND input->'source'->>'revision'<>$3 AND state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED') FOR UPDATE`, plugin["id"], b["external_id"], b["revision"]) {
		q.workflowCancel(old, true)
	}
	key := "mr:" + hash([]any{plugin["id"], b["external_id"], b["revision"]})
	var run M
	for _, binding := range q.workflowBindings("merge_request", str(plugin, "id"), str(plugin, "source_id")) {
		started := q.workflowStart(binding.definition, binding.graph, binding.node.ID, env, key, "live", "merge_request", str(b, "external_id"), "", nil)
		// A single current manual request grants one new bounded failure budget.
		// Polls and duplicate deliveries keep terminal failures terminal.
		requested := str(b, "manual_requested_at")
		analysis := obj(event, "analysis_result")
		if requested != "" && str(analysis, "manual_analysis_result") == "pending" && str(analysis, "manual_analysis_requested_at") == requested {
			started = q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, started["id"])
			if started["state"] == "FAILED" && len(q.wfRows(`SELECT id FROM wf_history WHERE run_id=$1 AND kind='manual_retry' AND data->>'requested_at'=$2`, started["id"], requested)) == 0 {
				q.workflowResume(started)
				q.wfHistory(started["id"], nil, "", "manual_retry", M{"requested_at": requested})
				started["state"] = "PENDING"
			}
		}
		if run == nil {
			run = started
		}
	}
	if run == nil {
		return M{"state": "SKIPPED"}
	}

	return M{"id": run["id"], "state": run["state"]}
}

func (q *request) workflowOptionalChoices() []M {
	choices := []M{}
	for _, c := range q.workflowCatalog() {
		if boolean(c, "builtin") || len(stringsArray(c["outputs"])) != 1 || str(c, "package_id") == "" {
			continue
		}
		choices = append(choices, M{"package_id": c["package_id"], "capability_id": str(c, "capability_id"), "component_id": strings.TrimPrefix(str(c, "id"), str(c, "plugin_id")+":"), "component_version": c["version"], "name": c["name"], "icon": c["icon"]})
	}
	for _, p := range q.workflowProviderRows(`SELECT p.id,coalesce(p.capability_id,'') AS capability_id FROM plugin_installations p JOIN communication_sources s ON s.id=p.source_id WHERE p.package_id='mr_review_workflow' AND p.enabled AND s.enabled AND NOT p.is_template AND NOT p.is_adapter AND p.package_manifest->>'kind'='workflow' AND p.permissions ? 'workflow.execute'`) {
		choices = append(choices, M{"package_id": "mr_review_workflow", "capability_id": p["capability_id"], "component_id": "builtin.mr_review", "component_version": 1, "name": "Ревью изменений кода", "icon": "/admin/assets/workflow-icons/builtin.mr_review.svg"})
	}
	return choices
}
func (q *request) workflowOptionalReport(n workflowNode) (report M) {
	report = M{"node_id": n.ID, "package_id": n.Parameters["package_id"], "capability_id": str(n.Parameters, "capability_id"), "component_id": n.Parameters["component_id"], "component_version": n.Parameters["component_version"], "available": false}
	defer func() {
		if p := recover(); p != nil {
			if e, ok := p.(apiError); ok && e.Status < 500 {
				report["error"] = e.Detail
			} else {
				panic(p)
			}
		}
	}()
	report["available"] = q.workflowOptionalTarget(n) != nil
	return report
}

// Upgrade saved legacy definitions, while active runs retain their frozen graph.
func (q *request) workflowMigrateOptionalDefinitions() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-optional-mr-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	convert := func(g workflowGraph) (workflowGraph, bool) {
		changed := false
		for i, n := range g.Nodes {
			if n.Type != "builtin.mr_review" {
				continue
			}
			providers := q.rows(`SELECT coalesce(package_id,id) AS package_id,coalesce(capability_id,'') AS capability_id FROM plugin_installations WHERE id=$1`, n.Parameters["plugin_id"])
			if len(providers) == 0 {
				continue
			}
			n.Type = "core.optional"
			n.Component = nil
			n.Parameters = M{"package_id": providers[0]["package_id"], "capability_id": providers[0]["capability_id"], "component_id": "builtin.mr_review", "component_version": 1, "config": M{}}
			g.Nodes[i] = n
			changed = true
		}
		return g, changed
	}
	for _, d := range q.wfRows(`SELECT * FROM wf_definitions WHERE builtin AND id LIKE 'plugin.%'`) {
		if draft, changed := convert(workflowDecode(d["draft"])); changed {
			q.wfExec(`UPDATE wf_definitions SET draft=$2,draft_revision=draft_revision+1,updated_at=now() WHERE id=$1`, d["id"], workflowJSON(draft))
		}
		if num(d, "published_version") > 0 {
			version := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
			if g, changed := convert(workflowDecode(version["graph"])); changed {
				next := int(num(q.wfOne(`SELECT max(version) AS version FROM wf_versions WHERE definition_id=$1`, d["id"]), "version")) + 1
				q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,$2,$3)`, d["id"], next, workflowJSON(g))
				q.wfExec(`UPDATE wf_definitions SET published_version=$2,updated_at=now() WHERE id=$1`, d["id"], next)
			}
		}
	}
}
