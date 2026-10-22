package server

import (
	"context"
	"fmt"
	"github.com/mumg/ai_secretary/backend/internal/store"
	"testing"
)

func workflowTestDefinition(t *testing.T, s *Server, g workflowGraph) string {
	t.Helper()
	d := call(t, s, "POST", "/api/v1/admin/workflows", M{"name": "Synthetic process"}, 201).(map[string]any)
	id := str(d, "id")
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic process", "revision": d["draft_revision"], "graph": g}, 200)
	return id
}
func TestWorkflowSimulationReviewIsolationAndResume(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic input"}, 201).(map[string]any)
	call(t, s, "GET", "/api/v1/admin/workflow-inputs?q=Synthetic", nil, 200)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.review", "core.create_task", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.name": "Synthetic draft"}}
	g.Nodes[3].Parameters = M{"title": "=context.name"}
	id := workflowTestDefinition(t, s, g)
	r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"], "request_id": newID()}, 202).(map[string]any)
	runID := str(r, "id")
	s.drainWorkflow(context.Background(), runID)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "WAITING_REVIEW" {
		t.Fatal("expected suspended simulation", run)
	}
	reviews := run["reviews"].([]any)
	if len(reviews) != 1 {
		t.Fatal(reviews)
	}
	review := reviews[0].(map[string]any)
	reviewID := str(review, "id")
	page := call(t, s, "GET", "/api/v1/review", nil, 200).(map[string]any)
	found := false
	for _, raw := range page["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == reviewID {
			found = item["is_simulation"] == true
		}
	}
	if !found {
		t.Fatal("simulation review not visible", page)
	}
	edited := call(t, s, "PUT", "/api/v1/review/"+reviewID+"/context", M{"revision": review["revision"], "context": M{"name": "Synthetic edited"}}, 200).(map[string]any)
	call(t, s, "POST", "/api/v1/review/"+reviewID+"/decision", M{"revision": review["revision"], "status": "APPROVED"}, 409)
	call(t, s, "POST", "/api/v1/review/"+reviewID+"/decision", M{"revision": edited["revision"], "status": "APPROVED"}, 200)
	call(t, s, "POST", "/api/v1/review/"+reviewID+"/decision", M{"revision": edited["revision"], "status": "APPROVED"}, 200)
	// A new server instance must continue from the saved approval, independently of UI lifetime.
	restarted := New(s.Pool, s.Config, s.Version)
	restarted.drainWorkflow(context.Background(), runID)
	run = call(t, restarted, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" {
		t.Fatal("simulation did not resume", run)
	}
	var count int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM tasks").Scan(&count); err != nil || count != 1 {
		t.Fatal("simulation wrote to live tasks", count, err)
	}
	if obj(obj(run, "output"), "context")["created_task"] == nil {
		t.Fatal("no simulated task", run)
	}
	if len(run["children"].([]any)) != 1 {
		t.Fatal("child process not created", run["children"])
	}
	history := run["history"].([]any)
	edits, transitions := 0, 0
	for _, raw := range history {
		h := raw.(map[string]any)
		if h["kind"] == "review_edit" {
			edits++
		}
		if h["kind"] == "transition" {
			transitions++
		}
	}
	if edits != 1 || transitions < 4 {
		t.Fatal("incomplete history", history)
	}
	session := call(t, s, "GET", "/api/v1/admin/workflow-session", nil, 200).(map[string]any)
	if session["run_id"] != runID {
		t.Fatal("debug session lost", session)
	}

	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+runID+"/discard-sandbox", M{"include_children": true}, 200)
	var remaining int
	check(s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM wf_runs WHERE id=$1 AND sandbox_schema<>''`, runID).Scan(&remaining))
	if remaining != 0 {
		t.Fatal("test data not discarded")
	}
	archived := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any)
	if len(archived["history"].([]any)) <= len(history) {
		t.Fatal("history lost after sandbox discard")
	}
}
func TestWorkflowBranchSkipsAndRejection(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic choice"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.condition", "core.set", "core.set", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"path": "original.title", "value": "Synthetic choice"}
	g.Nodes[2].Parameters = M{"values": M{"context.branch": "yes"}}
	g.Nodes[3].Parameters = M{"values": M{"context.branch": "no"}}
	g.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-2", Type: "main"}}, {{Node: "step-3", Type: "main"}}}}
	g.Connections["step-2"] = map[string][][]workflowConnection{"main": {{{Node: "step-4", Type: "main"}}}}
	id := workflowTestDefinition(t, s, g)
	r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(r, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
	if obj(obj(run, "output"), "context")["branch"] != "yes" {
		t.Fatal(run)
	}
	review := run["reviews"].([]any)[0].(map[string]any)
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"revision": review["revision"], "status": "REJECTED"}, 200)
	run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
	if run["state"] != "REJECTED" {
		t.Fatal(run)
	}
}
func TestWorkflowPublishedVersionAndConflict(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 1}, 409)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic updated", "revision": 2, "graph": g}, 200)
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Stale draft", "revision": 2, "graph": g}, 409)
}

func TestWorkflowMigratesExistingObjectsOnce(t *testing.T) {
	s := testServer(t)
	id := newID()
	_, err := s.job(context.Background(), func(q *request) bool { q.insert("tasks", M{"id": id, "title": "Synthetic migration"}); return true })
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "GET", "/api/v1/admin/workflows", nil, 200)
	call(t, s, "GET", "/api/v1/admin/workflows", nil, 200)
	var count int
	check(s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM wf_runs WHERE object_type='task' AND object_id=$1`, id).Scan(&count))
	if count != 1 {
		t.Fatal("migration duplicated or omitted an existing task", count)
	}
}

func workflowExplicitTaskConfirmation(t *testing.T, s *Server) string {
	t.Helper()
	id := workflowTestDefinition(t, s, workflowLegacyTaskConfirmation("task"))
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	return id
}

func TestWorkflowNativeTaskDecisionContinuesSameRun(t *testing.T) {
	for _, decision := range []string{"confirm", "reject"} {
		t.Run(decision, func(t *testing.T) {
			s := testServer(t)
			definitionID := workflowExplicitTaskConfirmation(t, s)
			var task M
			_, err := s.job(context.Background(), func(q *request) bool {
				task = q.createTask(M{"title": "Synthetic native decision", "status": "NEEDS_CONFIRMATION"})
				return true
			})
			check(err)
			var id string
			check(s.Pool.QueryRow(context.Background(), `SELECT id::text FROM wf_runs WHERE object_type='task' AND object_id=$1 AND definition_id=$2`, task["id"], definitionID).Scan(&id))
			s.drainWorkflow(context.Background(), id)
			run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
			if run["state"] != "WAITING_REVIEW" {
				t.Fatal(run)
			}
			review := run["reviews"].([]any)[0].(map[string]any)
			call(t, s, "POST", "/api/v1/tasks/"+str(task, "id")+"/"+decision, nil, 200)
			s.drainWorkflow(context.Background(), id)
			run = call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any)
			if run["state"] != "COMPLETED" {
				t.Fatal(run)
			}
			expected := "APPROVED"
			if decision == "reject" {
				expected = "REJECTED"
			}
			if run["reviews"].([]any)[0].(map[string]any)["state"] != expected {
				t.Fatal("native decision not persisted", run)
			}
			opposite := "REJECTED"
			if expected == opposite {
				opposite = "APPROVED"
			}
			call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": opposite, "revision": 2}, 409)
		})
	}
}

func TestWorkflowActionIdempotencyAndSnapshot(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic action input"}, 201).(map[string]any)
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	graph.Actions = []M{{"id": "synthetic", "label": "Synthetic action", "object_types": []string{"task"}, "node": "step-0"}}
	id := workflowTestDefinition(t, s, graph)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	actions := call(t, s, "GET", "/api/v1/workflow-actions?object_type=task&object_id="+str(task, "id"), nil, 200).(map[string]any)
	body := M{"object_type": "task", "object_id": task["id"], "revision": actions["revision"], "request_id": newID()}
	path := "/api/v1/workflow-actions/" + id + "/synthetic"
	first := call(t, s, "POST", path, body, 202).(map[string]any)
	call(t, s, "PATCH", "/api/v1/tasks/"+str(task, "id"), M{"title": "Synthetic changed input"}, 200)
	repeated := call(t, s, "POST", path, body, 202).(map[string]any)
	if repeated["id"] != first["id"] {
		t.Fatal("duplicate action created another run")
	}
	body["request_id"] = newID()
	call(t, s, "POST", path, body, 409)
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(first, "id"), nil, 200).(map[string]any)
	if obj(obj(run, "input"), "original")["title"] != "Synthetic action input" {
		t.Fatal("snapshot changed", run)
	}
}

func TestWorkflowLoopContinuesAcrossWorkers(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic loop input"}, 201).(map[string]any)
	body := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	body.Nodes[1].Parameters = M{"values": M{"context.last": "=context.loop.index"}}
	graph := workflowLinear([]string{"core.trigger", "core.loop", "core.finish"})
	graph.Nodes[1].Parameters = M{"iterations": 2, "body": body}
	id := workflowTestDefinition(t, s, graph)
	r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	for attempt := 0; attempt < 30; attempt++ {
		New(s.Pool, s.Config, s.Version).processWorkflowStep(context.Background(), "")
		_, err := s.Pool.Exec(context.Background(), `UPDATE wf_steps SET next_at=now() WHERE state='WAITING_CHILDREN'`)
		check(err)
	}
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
	if run["state"] != "COMPLETED" || len(run["children"].([]any)) != 2 || num(obj(obj(run, "output"), "context"), "last") != 1 {
		t.Fatal("loop lost progress", run)
	}
}

func TestWorkflowRetryPreservesCompletedSteps(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic retry source"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.create_task", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.name": "Synthetic constrained task"}}
	g.Nodes[2].Parameters = M{"title": "=context.name"}
	g.Nodes[2].Settings = M{"max_attempts": 1}
	id := workflowTestDefinition(t, s, g)
	run := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	var schema string
	check(s.Pool.QueryRow(context.Background(), `SELECT sandbox_schema FROM wf_runs WHERE id=$1`, run["id"]).Scan(&schema))
	_, err := s.Pool.Exec(context.Background(), `ALTER TABLE `+store.Quote(schema)+`.tasks ADD CONSTRAINT synthetic_retry CHECK(title<>'Synthetic constrained task')`)
	check(err)
	s.drainWorkflow(context.Background(), str(run, "id"))
	failed := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(run, "id"), nil, 200).(map[string]any)
	if failed["state"] != "FAILED" {
		t.Fatal("expected failure", failed["state"])
	}
	_, err = s.Pool.Exec(context.Background(), `ALTER TABLE `+store.Quote(schema)+`.tasks DROP CONSTRAINT synthetic_retry`)
	check(err)
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(run, "id")+"/resume", M{}, 200)
	New(s.Pool, s.Config, s.Version).drainWorkflow(context.Background(), str(run, "id"))
	completed := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(run, "id"), nil, 200).(map[string]any)
	if completed["state"] != "COMPLETED" {
		t.Fatal("did not resume", completed["state"])
	}
	for _, raw := range completed["steps"].([]any) {
		step := raw.(map[string]any)
		expected := 1
		if step["node_id"] == "step-2" {
			expected = 2
		}
		if int(num(step, "attempts")) != expected {
			t.Fatal("completed step repeated", step["node_id"], step["attempts"])
		}
	}
}

func TestWorkflowParallelMergeAndConflict(t *testing.T) {
	for _, conflict := range []bool{false, true} {
		t.Run(fmt.Sprint(conflict), func(t *testing.T) {
			s := testServer(t)
			task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic parallel source"}, 201).(map[string]any)
			g := workflowLinear([]string{"core.trigger", "core.set", "core.set", "core.merge", "core.finish"})
			right := "context.right"
			if conflict {
				right = "context.left"
			}
			g.Nodes[1].Parameters = M{"values": M{"context.left": 1}}
			g.Nodes[2].Parameters = M{"values": M{right: 2}}
			g.Connections["step-0"] = map[string][][]workflowConnection{"main": {{{Node: "step-1", Type: "main"}, {Node: "step-2", Type: "main"}}}}
			g.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-3", Type: "main"}}}}
			id := workflowTestDefinition(t, s, g)
			r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
			s.drainWorkflow(context.Background(), str(r, "id"))
			run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
			expected := "COMPLETED"
			if conflict {
				expected = "FAILED"
			}
			if run["state"] != expected {
				t.Fatal("merge state", run["state"], expected)
			}
			if !conflict {
				c := obj(obj(run, "output"), "context")
				if num(c, "left") != 1 || num(c, "right") != 2 {
					t.Fatal("lost branch data", c)
				}
			}
		})
	}
}

func TestWorkflowSimulationMissingLinkedResourceIsExplicit(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_resource", "label": "Synthetic linked resource", "permissions": []string{pluginResourceRead}}, 201)
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,pattern,resource_type,operations,active) VALUES('synthetic_resource','https://wiki.example.test/','https://wiki[.]example[.]test/docs/[0-9]+','document','["availability","get"]',true)`)
	check(err)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_mail", "label": "Synthetic mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_mail", "source_type": "imap", "external_id": "synthetic-linked-event", "event_type": "email", "subject": "Synthetic linked resource", "body": "See https://wiki.example.test/docs/123", "occurred_at": workflowDate()}, 202).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "builtin.event.prepare", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	r := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "event", "object_id": event["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(r, "id"))
	run := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any)
	gaps := workflowRecords(obj(obj(run, "output"), "context")["simulation_gaps"])
	if run["state"] != "COMPLETED" || len(gaps) != 1 || gaps[0]["state"] != "SIMULATION_UNAVAILABLE" {
		t.Fatal("simulation waits on live source workers", run["state"], gaps)
	}
	var count int
	check(s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM external_resource_contexts`).Scan(&count))
	if count != 0 {
		t.Fatal("simulation queued a live resource read")
	}
	call(t, s, "POST", "/api/v1/admin/workflow-runs/"+str(r, "id")+"/discard-sandbox", M{"include_children": true}, 200)
}
