package server

import (
	"context"
	"testing"
	"time"
)

func workflowPublishObjectTest(t *testing.T, s *Server, g workflowGraph) string {
	t.Helper()
	id := workflowTestDefinition(t, s, g)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	return id
}
func TestWorkflowObjectFanOutIndependentContextsAndReview(t *testing.T) {
	s := testServer(t)
	ids := []string{}
	for i, kind := range []string{"core.review", "core.finish"} {
		g := workflowLinear([]string{"core.trigger", "core.set", kind})
		g.Nodes[0].Parameters = M{"object_type": "task"}
		g.Nodes[1].Parameters = M{"values": M{"context.independent": i}}
		// Two matching input nodes of one process must not double its runs.
		if i == 1 {
			n := g.Nodes[0]
			n.ID = "another-input"
			g.Nodes = append(g.Nodes, n)
			g.Connections[n.ID] = g.Connections["step-0"]
		}
		ids = append(ids, workflowPublishObjectTest(t, s, g))
	}
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic parallel input"}, 201).(map[string]any)
	runs := []M{}
	policyJob(t, s, func(q *request) {
		runs = q.wfRows(`SELECT * FROM wf_runs WHERE object_id=$1 AND definition_id=ANY($2) ORDER BY definition_id`, task["id"], ids)
	})
	if len(runs) != 2 {
		t.Fatal("one occurrence must start every process exactly once", len(runs))
	}
	for _, run := range runs {
		s.drainWorkflow(context.Background(), str(run, "id"))
	}
	for i, id := range ids {
		var run M
		policyJob(t, s, func(q *request) {
			run = q.wfOne(`SELECT * FROM wf_runs WHERE definition_id=$1 AND object_id=$2`, id, task["id"])
		})
		expected := "WAITING_REVIEW"
		if i == 1 {
			expected = "COMPLETED"
		}
		if run["state"] != expected || num(obj(obj(run, "output"), "context"), "independent") != float64(i) {
			t.Fatal("processes blocked or shared mutable context", run["state"])
		}
	}
}
func TestWorkflowMRObjectCreationStartsProcessesAndCreatesTaskAtEnd(t *testing.T) {
	s := testServer(t)
	credentials := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_mr_source", "label": "Synthetic MR source", "permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "merge_request"}
	sibling := workflowPublishObjectTest(t, s, g)
	workflowPublishObjectTest(t, s, workflowMRDefault())
	body := M{"mode": "assigned_delta", "tasks": []M{{"external_id": "project/mr/1", "title": "Synthetic MR", "status": "NEW", "defer_task": true, "object_type": "merge_request", "revision": "sha-a", "workflow_input": M{"title": "Synthetic MR", "content": "Synthetic diff", "complete": true, "revision": "sha-a"}}}}
	signedPluginPathCall(t, s, "synthetic_mr_source", str(credentials, "secret"), "synthetic_mr_object_nonce_0001", "tasks:batch", body, 200)
	var runs []M
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS total FROM tasks`), "total") != 0 {
			t.Fatal("task created before processing")
		}
		runs = q.wfRows(`SELECT * FROM wf_runs WHERE object_type='merge_request'`)
	})
	if len(runs) != 2 {
		t.Fatal("MR creation did not fan out", len(runs))
	}
	for _, run := range runs {
		s.drainWorkflow(context.Background(), str(run, "id"))
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS total FROM tasks`), "total") != 1 {
			t.Fatal("final generic task step did not create a task")
		}
		task := q.one(`SELECT * FROM tasks`)
		if task["description"] != "Synthetic diff" || task["source_event_id"] == nil {
			t.Fatal("task lost MR content or provenance")
		}
		if q.wfOne(`SELECT state FROM wf_runs WHERE definition_id=$1`, sibling)["state"] != "WAITING_REVIEW" {
			t.Fatal("sibling review was not independent")
		}
	})
	signedPluginPathCall(t, s, "synthetic_mr_source", str(credentials, "secret"), "synthetic_mr_object_nonce_0002", "tasks:batch", body, 200)
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS total FROM wf_runs WHERE object_type='merge_request'`), "total") != 2 {
			t.Fatal("duplicate delivery restarted processes")
		}
	})
	// A new revision updates the linked task, rather than creating a duplicate.
	obj := body["tasks"].([]M)[0]
	obj["revision"] = "sha-b"
	obj["workflow_input"] = M{"title": "Synthetic MR", "content": "Synthetic revised diff", "complete": true, "revision": "sha-b"}
	signedPluginPathCall(t, s, "synthetic_mr_source", str(credentials, "secret"), "synthetic_mr_object_nonce_0003", "tasks:batch", body, 200)
	policyJob(t, s, func(q *request) {
		runs = q.wfRows(`SELECT * FROM wf_runs WHERE object_type='merge_request' AND input->'source'->>'revision'='sha-b'`)
	})
	if len(runs) != 2 {
		t.Fatal("new MR revision did not start every process", len(runs))
	}
	for _, run := range runs {
		s.drainWorkflow(context.Background(), str(run, "id"))
	}
	policyJob(t, s, func(q *request) {
		if q.one(`SELECT description FROM tasks`)["description"] != "Synthetic revised diff" {
			t.Fatal("final task was not updated with the new revision")
		}
		if num(q.one(`SELECT count(*) AS total FROM tasks`), "total") != 1 {
			t.Fatal("new revision duplicated the task")
		}
	})
}
func TestWorkflowTriggerObjectTypeRequiredAndMRIsGenericOptional(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{}
	id := workflowTestDefinition(t, s, g)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 422)
	for _, c := range workflowBuiltinComponents() {
		if c["id"] == "builtin.mr_review" {
			t.Fatal("code review must not be a separate palette element")
		}
	}
	mr := workflowMRDefault()
	if mr.Nodes[0].Parameters["object_type"] != "merge_request" || mr.Nodes[1].Type != "core.optional" || mr.Nodes[3].Type != "core.create_task" {
		t.Fatal("MR must be a general processing graph")
	}
}

func TestWorkflowEventRetryResumesFailedSiblingWithoutRestartingCompleted(t *testing.T) {
	s := testServer(t)
	ids := []string{}
	for _, kind := range []string{"core.finish", "core.javascript"} {
		g := workflowLinear([]string{"core.trigger", kind})
		g.Nodes[0].Parameters = M{"object_type": "email"}
		if kind == "core.javascript" {
			g.Nodes[1].Parameters = M{"code": "throw Error('Synthetic processing failure')"}
			g.Nodes[1].Settings = M{"max_attempts": 1}
		}
		ids = append(ids, workflowPublishObjectTest(t, s, g))
	}
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_parallel_mail", "label": "Synthetic mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_parallel_mail", "source_type": "imap", "external_id": "synthetic-parallel-retry", "event_type": "email", "subject": "Synthetic retry", "body": "Synthetic body", "occurred_at": workflowDate()}, 202).(map[string]any)
	var runs []M
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		q.wfExec(`UPDATE wf_definitions SET enabled=false WHERE id='builtin.events'`)
		q.workflowStartEvent(q.get("communication_events", event["id"]))
		runs = q.wfRows(`SELECT * FROM wf_runs WHERE object_type='event' AND object_id=$1`, event["id"])
	})
	if len(runs) != 2 {
		t.Fatal("event did not fan out")
	}
	for _, run := range runs {
		s.drainWorkflow(context.Background(), str(run, "id"))
	}
	call(t, s, "POST", "/api/v1/events/"+str(event, "id")+"/analyze", nil, 200)
	policyJob(t, s, func(q *request) {
		id := q.workflowStartEvent(q.get("communication_events", event["id"]))
		failed := q.wfOne(`SELECT id,state FROM wf_runs WHERE definition_id=$1 AND object_id=$2`, ids[1], event["id"])
		if id != failed["id"] || num(q.wfOne(`SELECT count(*) AS total FROM wf_runs WHERE object_type='event' AND object_id=$1`, event["id"]), "total") != 2 {
			t.Fatal("retry restarted completed siblings")
		}
		if q.wfOne(`SELECT state FROM wf_runs WHERE definition_id=$1 AND object_id=$2`, ids[0], event["id"])["state"] != "COMPLETED" {
			t.Fatal("completed process was changed")
		}
	})
}

func TestWorkflowSiblingStatusDoesNotHoldTaskLockWhileWaitingForObject(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.create_task", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "email"}
	workflowPublishObjectTest(t, s, g)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_lock_mail", "label": "Synthetic lock mail", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_lock_mail", "source_type": "imap", "external_id": "synthetic-lock-object", "event_type": "email", "subject": "Synthetic task", "body": "Synthetic body", "occurred_at": workflowDate()}, 202).(map[string]any)
	var id string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		q.wfExec(`UPDATE wf_definitions SET enabled=false WHERE id='builtin.events'`)
		id = q.workflowStartEvent(q.get("communication_events", event["id"]))
	})
	if !s.processWorkflowStep(context.Background(), id) {
		t.Fatal("trigger did not execute")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tx, err := s.Pool.Begin(ctx)
	check(err)
	defer tx.Rollback(context.Background())
	_, err = tx.Exec(ctx, `SELECT id FROM communication_events WHERE id=$1 FOR NO KEY UPDATE`, event["id"])
	check(err)
	done := make(chan bool, 1)
	go func() { done <- s.processWorkflowStep(ctx, id) }()
	committed := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		var count int
		check(s.Pool.QueryRow(ctx, `SELECT count(*) FROM tasks`).Scan(&count))
		if count == 1 {
			committed = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !committed {
		t.Fatal("task transaction waited for the source status row")
	}
	var unlocked bool
	check(tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, taskWriteLock).Scan(&unlocked))
	if !unlocked {
		t.Fatal("source status update retained the task lock")
	}
	check(tx.Commit(ctx))
	select {
	case worked := <-done:
		if !worked {
			t.Fatal("task step failed")
		}
	case <-ctx.Done():
		t.Fatal("source status did not resume")
	}
}
