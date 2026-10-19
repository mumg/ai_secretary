package server

import (
	"strings"
	"testing"
)

func TestWorkflowMergeIndependentAndConflictingEdits(t *testing.T) {
	base := M{"nodes": []any{M{"id": "a", "parameters": M{"x": 1, "y": 1}}}}
	local := M{"nodes": []any{M{"id": "a", "parameters": M{"x": 2, "y": 1}}, M{"id": "user", "parameters": M{}}}}
	incoming := M{"nodes": []any{M{"id": "a", "parameters": M{"x": 1, "y": 3}}, M{"id": "new", "parameters": M{}}}}
	merge := func(b, l, r any, choices M) (any, []M) {
		m := workflowMerger{choices: choices}
		v := m.merge(workflowMergeValue{workflowJSONValue(b), true}, workflowMergeValue{workflowJSONValue(l), true}, workflowMergeValue{workflowJSONValue(r), true}, "/graph")
		return v.value, m.conflicts
	}
	result, conflicts := merge(base, local, incoming, nil)
	if len(conflicts) != 0 {
		t.Fatal(conflicts)
	}
	nodes := workflowRecords(workflowMap(result)["nodes"])
	if len(nodes) != 3 || num(obj(nodes[0], "parameters"), "x") != 2 || num(obj(nodes[0], "parameters"), "y") != 3 {
		t.Fatal(result)
	}
	incoming = M{"nodes": []any{M{"id": "a", "parameters": M{"x": 4, "y": 1}}}}
	_, conflicts = merge(base, local, incoming, nil)
	if len(conflicts) != 1 || str(conflicts[0], "path") != "/graph/nodes/a/parameters/x" {
		t.Fatal(conflicts)
	}
	result, conflicts = merge(base, local, incoming, M{"/graph/nodes/a/parameters/x": "incoming"})
	if !boolean(conflicts[0], "resolved") || num(obj(workflowRecords(workflowMap(result)["nodes"])[0], "parameters"), "x") != 4 {
		t.Fatal(result, conflicts)
	}
	_, conflicts = merge(base, local, M{"nodes": []any{}}, nil)
	if len(conflicts) != 1 || str(conflicts[0], "reason") != "delete_or_add" {
		t.Fatal(conflicts)
	}
}

func TestWorkflowDeleteUserProcessAndProtectBase(t *testing.T) {
	s := testServer(t)
	call(t, s, "GET", "/api/v1/admin/workflows", nil, 200)
	call(t, s, "DELETE", "/api/v1/admin/workflows/builtin.unhandled_object", nil, 409)
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	id := workflowPublishObjectTest(t, s, g)
	var run M
	policyJob(t, s, func(q *request) {
		q.workflowEmit("meeting_result.created", M{"id": newID(), "title": "Synthetic result"})
		run = q.wfOne(`SELECT * FROM wf_runs WHERE definition_id=$1`, id)
	})
	call(t, s, "DELETE", "/api/v1/admin/workflows/"+id, nil, 409)
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(run, "id")+"/cancel", M{"include_children": true}, 200)
	call(t, s, "DELETE", "/api/v1/admin/workflows/"+id, nil, 204)
	items := call(t, s, "GET", "/api/v1/admin/workflows", nil, 200).(map[string]any)["items"]
	for _, item := range workflowRecords(items) {
		if item["id"] == id {
			t.Fatal("deleted process listed")
		}
	}
	detail := call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any)
	if len(workflowRecords(detail["runs"])) != 1 {
		t.Fatal("history lost")
	}
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": detail["draft_revision"]}, 409)
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"revision": detail["draft_revision"], "name": "Synthetic edited process", "graph": g}, 409)
	policyJob(t, s, func(q *request) {
		bindings := q.workflowBindings("meeting_result.created", "application")
		if len(bindings) != 1 || bindings[0].definition["id"] != "builtin.unhandled_object" {
			t.Fatal("deleted process still routes", bindings)
		}
	})
}

func TestWorkflowUpdatePreservesDraftAndResolvesConflicts(t *testing.T) {
	s := testServer(t)
	id := "synthetic.updatable"
	base := workflowLinear([]string{"core.trigger", "core.finish"})
	policyJob(t, s, func(q *request) {
		q.workflowSyncDefinition(id, "Synthetic process", "Original", base, "1", "", true, false)
	})
	d := call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any)
	draft := workflowDecode(d["draft"])
	draft.Nodes[1].Position[0] = 777
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "User process", "description": "Original", "revision": d["draft_revision"], "graph": draft}, 200)
	next := workflowDecode(workflowMap(base))
	next.Nodes[1].Name = "Updated finish"
	policyJob(t, s, func(q *request) {
		q.workflowSyncDefinition(id, "Synthetic process", "Updated description", next, "2", "", true, false)
		row := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, id)
		if row["name"] != "User process" || row["description"] != "Updated description" || len(obj(row, "pending_update")) > 0 {
			t.Fatal(row)
		}
		dg := workflowDecode(row["draft"])
		pg := workflowDecode(q.workflowDefinition(id)["graph"])
		if dg.Nodes[1].Position[0] != 777 || pg.Nodes[1].Position[0] == 777 || pg.Nodes[1].Name != "Updated finish" {
			t.Fatal("unpublished edits leaked or update lost", dg, pg)
		}
		q.workflowSyncDefinition(id, "Upstream rename", "Updated description", next, "3", "", true, false)
	})
	d = call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any)
	pending := obj(M(d), "pending_update")
	if len(workflowRecords(pending["conflicts"])) != 1 {
		t.Fatal(pending)
	}
	choices := M{}
	for _, c := range workflowRecords(pending["conflicts"]) {
		choices[str(c, "path")] = "local"
	}
	path := "/api/v1/admin/workflows/" + id + "/resolve-update"
	call(t, s, "POST", path, M{"revision": 0, "update_id": pending["id"], "resolutions": choices}, 409)
	call(t, s, "POST", path, M{"revision": d["draft_revision"], "update_id": pending["id"], "resolutions": M{}}, 422)
	result := call(t, s, "POST", path, M{"revision": d["draft_revision"], "update_id": pending["id"], "resolutions": choices}, 200).(map[string]any)
	if result["name"] != "User process" || len(obj(M(result), "pending_update")) > 0 {
		t.Fatal(result)
	}
}

// Synthetic reproduction of a legacy send node upgraded into JS + mail while
// the new template inserts a condition and reuses the old positional node IDs.
func workflowStructuralUpdateFixture(t *testing.T, s *Server, id string) {
	t.Helper()
	legacy := workflowLinear([]string{"core.trigger", "builtin.meeting_mail.send", "core.finish"})
	legacy.Nodes[0].Parameters = M{"event_types": []string{"meeting_mail.created"}}
	local, _ := workflowUpgradeMeetingMail(workflowDecode(workflowMap(legacy)))
	local.Nodes[0].Parameters = M{"object_type": "meeting_mail"}
	local.Nodes[1].Parameters["code"] = str(local.Nodes[1].Parameters, "code") + "\ncontext.synthetic_user_edit = true;"
	var incoming workflowGraph
	for _, d := range workflowBackgroundDefaults() {
		if d["id"] == "builtin.meeting_mail" {
			incoming = d["graph"].(workflowGraph)
		}
	}
	policyJob(t, s, func(q *request) {
		q.workflowSyncDefinition(id, "Synthetic structural process", "", local, "1", "", true, false)
		q.wfExec(`UPDATE wf_definitions SET upstream_base=$2 WHERE id=$1`, id, workflowJSON(workflowMergeDocument("Synthetic structural process", "", legacy)))
		q.workflowSyncDefinition(id, "Synthetic structural process", "", incoming, "2", "", true, false)
	})
}

func TestWorkflowUpdateStructuralConflictPreviewAndApply(t *testing.T) {
	for _, side := range []string{"local", "incoming"} {
		t.Run(side, func(t *testing.T) {
			s := testServer(t)
			id := "synthetic.structural.update"
			workflowStructuralUpdateFixture(t, s, id)
			path := "/api/v1/admin/workflows/" + id
			d := call(t, s, "GET", path, nil, 200).(map[string]any)
			pending := obj(M(d), "pending_update")
			choices := M{}
			for _, c := range workflowRecords(pending["conflicts"]) {
				choices[str(c, "path")] = "incoming"
			}
			if len(choices) != 6 {
				t.Fatal("fixture did not reproduce the six field conflicts", pending)
			}
			body := M{"revision": d["draft_revision"], "update_id": pending["id"], "resolutions": choices}
			preview := call(t, s, "POST", path+"/preview-update", body, 200).(map[string]any)
			if num(M(preview), "unresolved") != 2 {
				t.Fatal("new graph conflicts were not shown", preview)
			}
			for _, c := range workflowRecords(preview["conflicts"]) {
				if c["path"] != "/draft/graph" && c["path"] != "/published/graph" {
					t.Fatal("expected graph conflict", c)
				}
				choices[str(c, "path")] = side
			}
			// Preview must never mutate the active graph, revision, baseline, or pending update.
			unchanged := call(t, s, "GET", path, nil, 200).(map[string]any)
			if hash(unchanged) != hash(d) {
				t.Fatal("preview mutated the definition")
			}
			preview = call(t, s, "POST", path+"/preview-update", body, 200).(map[string]any)
			if num(M(preview), "unresolved") != 0 {
				t.Fatal(preview)
			}
			result := call(t, s, "POST", path+"/resolve-update", body, 200).(map[string]any)
			if len(obj(M(result), "pending_update")) > 0 {
				t.Fatal("update not applied")
			}
			g := workflowDecode(result["draft"])
			if side == "local" {
				if len(g.Nodes) != 4 || g.Nodes[1].Type != "core.javascript" || !strings.Contains(str(g.Nodes[1].Parameters, "code"), "synthetic_user_edit") {
					t.Fatal("user graph lost", g)
				}
			} else if len(g.Nodes) != 5 || g.Nodes[1].Type != "core.condition" {
				t.Fatal("incoming graph not selected", g)
			}
		})
	}
}

func TestWorkflowUnmodifiedMigratedTemplateUpdatesDirectly(t *testing.T) {
	s := testServer(t)
	id := "synthetic.unmodified.migration"
	legacy := workflowLinear([]string{"core.trigger", "builtin.meeting_mail.send", "core.finish"})
	legacy.Nodes[0].Parameters = M{"event_types": []string{"meeting_mail.created"}}
	migrated, _ := workflowUpgradeMeetingMail(workflowDecode(workflowMap(legacy)))
	migrated, _ = workflowUpgradeObjectTriggers(migrated, id)
	var incoming workflowGraph
	for _, template := range workflowBackgroundDefaults() {
		if template["id"] == "builtin.meeting_mail" {
			incoming = template["graph"].(workflowGraph)
		}
	}
	policyJob(t, s, func(q *request) {
		q.workflowSyncDefinition(id, "Synthetic unmodified process", "", migrated, "1", "", true, false)
		q.wfExec(`UPDATE wf_definitions SET upstream_base=$2,enabled=false WHERE id=$1`, id, workflowJSON(workflowMergeDocument("Synthetic unmodified process", "", legacy)))
		before := q.workflowDefinition(id)
		run := q.workflowStart(before, workflowDecode(before["graph"]), migrated.Nodes[0].ID, workflowSyntheticUpdateInput(), "synthetic-old-run", "live", "meeting_mail", newID(), "", nil)
		oldRunHash := hash(run["graph"])
		q.workflowSyncDefinition(id, "Synthetic unmodified process", "", incoming, "2", "", true, false)
		after := q.workflowDefinition(id)
		if len(obj(after, "pending_update")) > 0 || after["enabled"] != false || hash(workflowMergeGraph(workflowDecode(after["draft"]))) != hash(workflowMergeGraph(incoming)) || hash(workflowMergeGraph(workflowDecode(after["graph"]))) != hash(workflowMergeGraph(incoming)) {
			t.Fatal("unmodified migrated template was not replaced directly")
		}
		if num(after, "published_version") != 2 {
			t.Fatal("changed template must create exactly one version")
		}
		if hash(q.wfOne(`SELECT graph FROM wf_runs WHERE id=$1`, run["id"])["graph"]) != oldRunHash {
			t.Fatal("existing run changed")
		}
		revision := after["draft_revision"]
		q.workflowSyncDefinition(id, "Synthetic unmodified process", "", incoming, "3", "", true, false)
		same := q.workflowDefinition(id)
		if same["published_version"] != after["published_version"] || same["draft_revision"] != revision {
			t.Fatal("identical release created a process revision")
		}
	})
}
func workflowSyntheticUpdateInput() M {
	return M{"date": nil, "source": M{"id": "application", "kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Synthetic document", "original": M{}, "context": M{}}
}
func TestWorkflowSameTemplateKeepsVersionAndRefreshesNewRunPins(t *testing.T) {
	s := testServer(t)
	pluginID := "synthetic_updated_component"
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": pluginID, "label": "Synthetic component", "permissions": []string{pluginWorkflowExecute}}, 201)
	component := M{"id": "process", "name": "Synthetic step", "version": 1, "outputs": []string{"Done"}, "parameters_schema": M{"type": "object"}, "reads": []string{"title"}, "writes": []string{"context.receipt"}}
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE plugin_installations SET package_manifest=$2,package_sha256=$3 WHERE id=$1`, pluginID, workflowJSON(M{"workflow_components": []M{component}}), strings.Repeat("a", 64))
	})
	call(t, s, "POST", "/api/v1/admin/plugins/"+pluginID+"/enable", M{}, 200)
	policyJob(t, s, func(q *request) {
		id := "synthetic.unchanged.package.process"
		graph := workflowLinear([]string{"core.trigger", pluginID + ":process", "core.finish"})
		q.workflowSyncDefinition(id, "Synthetic package process", "", graph, "1", pluginID, false, false)
		before := q.workflowDefinition(id)
		old := q.workflowStart(before, workflowDecode(before["graph"]), graph.Nodes[0].ID, workflowSyntheticUpdateInput(), "old", "live", "task", newID(), "", nil)
		oldHash := hash(old["graph"])
		q.exec(`UPDATE plugin_installations SET package_sha256=$2 WHERE id=$1`, pluginID, strings.Repeat("b", 64))
		q.workflowSyncDefinition(id, "Synthetic package process", "", graph, "2", pluginID, false, false)
		after := q.workflowDefinition(id)
		if num(after, "published_version") != 1 || after["draft_revision"] != before["draft_revision"] || hash(before["graph"]) != hash(after["graph"]) {
			t.Fatal("package digest created a process version")
		}
		if str(after, "upstream_version") != "2" {
			t.Fatal("package version metadata not updated")
		}
		next := q.workflowStart(after, workflowDecode(after["graph"]), graph.Nodes[0].ID, workflowSyntheticUpdateInput(), "new", "live", "task", newID(), "", nil)
		if workflowDecode(next["graph"]).Nodes[1].Component["digest"] != strings.Repeat("b", 64) {
			t.Fatal("new run retained obsolete provider")
		}
		nested := workflowLinear([]string{"core.trigger", "core.loop", "core.finish"})
		nested.Nodes[1].Parameters = M{"body": workflowDecode(before["graph"]), "items_path": "context.items"}
		nestedID := "synthetic.nested.provider.process"
		q.workflowSyncDefinition(nestedID, "Synthetic nested process", "", nested, "1", pluginID, false, false)
		nestedDef := q.workflowDefinition(nestedID)
		nestedRun := q.workflowStart(nestedDef, workflowDecode(nestedDef["graph"]), nested.Nodes[0].ID, workflowSyntheticUpdateInput(), "nested", "live", "task", newID(), "", nil)
		body := workflowDecode(workflowDecode(nestedRun["graph"]).Nodes[1].Parameters["body"])
		if body.Nodes[1].Component["digest"] != strings.Repeat("b", 64) {
			t.Fatal("nested graph did not resolve the root run's provider")
		}
		q.exec(`UPDATE plugin_installations SET package_sha256=$2 WHERE id=$1`, pluginID, strings.Repeat("c", 64))
		nestedChild := q.workflowStart(nestedDef, body, body.Nodes[0].ID, workflowSyntheticUpdateInput(), "nested-child", "live", "task", newID(), "", nestedRun["id"])
		if workflowDecode(nestedChild["graph"]).Nodes[1].Component["digest"] != strings.Repeat("b", 64) {
			t.Fatal("nested child rebound after its root started")
		}
		if hash(q.wfOne(`SELECT graph FROM wf_runs WHERE id=$1`, old["id"])["graph"]) != oldHash {
			t.Fatal("existing run was rebound")
		}
		child := q.workflowStart(after, workflowDecode(old["graph"]), graph.Nodes[0].ID, workflowSyntheticUpdateInput(), "child", "live", "task", newID(), "", old["id"])
		if workflowDecode(child["graph"]).Nodes[1].Component["digest"] != strings.Repeat("a", 64) {
			t.Fatal("child lost its parent's provider snapshot")
		}
	})
}
func TestWorkflowIdenticalPublishDoesNotCreateVersion(t *testing.T) {
	s := testServer(t)
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, graph)
	for i := 0; i < 2; i++ {
		result := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200).(map[string]any)
		if num(result, "version") != 1 {
			t.Fatal("identical publish created another version")
		}
	}
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS count FROM wf_versions WHERE definition_id=$1`, id), "count") != 1 {
			t.Fatal("duplicate publication persisted")
		}
	})
}
func TestWorkflowPendingUntouchedUpdateIsRepaired(t *testing.T) {
	for _, edited := range []bool{false, true} {
		label := "untouched"
		if edited {
			label = "edited"
		}
		t.Run(label, func(t *testing.T) {
			s := testServer(t)
			policyJob(t, s, func(q *request) {
				id := "synthetic.pending.untouched"
				base := workflowLinear([]string{"core.trigger", "core.finish"})
				q.workflowSyncDefinition(id, "Synthetic pending process", "", base, "1", "", true, false)
				incoming := workflowDecode(workflowMap(base))
				incoming.Nodes[1].Name = "Incoming finish"
				pending := M{"id": "synthetic-pending", "version": "2", "incoming": workflowMergeDocument("Synthetic pending process", "", incoming)}
				if edited {
					local := workflowDecode(workflowMap(base))
					local.Nodes[1].Name = "User finish"
					q.wfExec(`UPDATE wf_definitions SET draft=$2 WHERE id=$1`, id, workflowJSON(local))
				}
				q.wfExec(`UPDATE wf_definitions SET pending_update=$2 WHERE id=$1`, id, workflowJSON(pending))
				q.wfExec(`DELETE FROM wf_sessions WHERE id='migration-direct-process-updates-v1'`)
				q.workflowRefreshUnmodifiedUpdates()
				after := q.workflowDefinition(id)
				if edited {
					if len(obj(after, "pending_update")) == 0 || workflowDecode(after["draft"]).Nodes[1].Name != "User finish" {
						t.Fatal("user conflict was overwritten")
					}
				} else if len(obj(after, "pending_update")) > 0 || num(after, "published_version") != 2 {
					t.Fatal("untouched pending update was not repaired")
				}
			})
		})
	}
}

func TestWorkflowPublishedEditIsNotReplaced(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		id := "synthetic.published.edit"
		base := workflowLinear([]string{"core.trigger", "core.finish"})
		q.workflowSyncDefinition(id, "Synthetic edited process", "", base, "1", "", true, false)
		edited := workflowDecode(workflowMap(base))
		edited.Nodes[1].Name = "User finish"
		q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,2,$2)`, id, workflowJSON(edited))
		q.wfExec(`UPDATE wf_definitions SET published_version=2 WHERE id=$1`, id)
		incoming := workflowDecode(workflowMap(base))
		incoming.Nodes[1].Name = "Incoming finish"
		q.workflowSyncDefinition(id, "Synthetic edited process", "", incoming, "2", "", true, false)
		after := q.workflowDefinition(id)
		if len(obj(after, "pending_update")) == 0 || workflowDecode(after["graph"]).Nodes[1].Name != "User finish" {
			t.Fatal("published user edit replaced despite unchanged draft")
		}
	})
}
func TestWorkflowMetadataUpdateKeepsGraphVersion(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		id := "synthetic.metadata.update"
		graph := workflowLinear([]string{"core.trigger", "core.finish"})
		q.workflowSyncDefinition(id, "Synthetic original process", "Original", graph, "1", "", true, false)
		q.workflowSyncDefinition(id, "Synthetic renamed process", "Updated description", graph, "2", "", true, false)
		after := q.workflowDefinition(id)
		if num(after, "published_version") != 1 || after["name"] != "Synthetic renamed process" || after["description"] != "Updated description" {
			t.Fatal("metadata-only update created a graph version")
		}
	})
}
