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
