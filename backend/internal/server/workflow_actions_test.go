package server

import (
	"context"
	"testing"
	"time"
)

func TestWorkflowTriggerActionChecksAndManualStart(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "task", "action": M{"id": "approve", "label": "Synthetic approval", "checks": []M{
		{"path": "title", "operator": "contains", "value": "sample", "ignore_case": true},
		{"path": "creator", "operator": "is_me"},
		{"path": "original.status", "operator": "equals", "value": "NEW"},
	}}}
	id := workflowPublishObjectTest(t, s, g)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic SAMPLE input"}, 201).(map[string]any)
	listPath := "/api/v1/workflow-actions?object_type=task&object_id=" + str(task, "id")
	list := func() M { return M(call(t, s, "GET", listPath, nil, 200).(map[string]any)) }
	actions := list()
	if len(workflowRecords(actions["items"])) != 1 {
		t.Fatal(actions)
	}
	policyJob(t, s, func(q *request) {
		if len(q.wfRows(`SELECT id FROM wf_runs WHERE definition_id=$1`, id)) != 0 {
			t.Fatal("manual action ran on object creation")
		}
	})
	payload := M{"object_type": "task", "object_id": task["id"], "revision": actions["revision"], "request_id": newID()}
	actionPath := "/api/v1/workflow-actions/" + id + "/approve"
	run := call(t, s, "POST", actionPath, payload, 202).(map[string]any)
	detail := call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(run, "id"), nil, 200).(map[string]any)
	if detail["start_node"] != "step-0" {
		t.Fatal("wrong action entry", detail)
	}
	call(t, s, "PATCH", "/api/v1/tasks/"+str(task, "id"), M{"title": "Other title"}, 200)
	if len(workflowRecords(list()["items"])) != 0 {
		t.Fatal("title predicate ignored")
	}
	payload["request_id"] = newID()
	payload["revision"] = list()["revision"]
	call(t, s, "POST", actionPath, payload, 409)
	call(t, s, "PATCH", "/api/v1/tasks/"+str(task, "id"), M{"title": "Synthetic sample restored"}, 200)
	if len(workflowRecords(list()["items"])) != 1 {
		t.Fatal("matching action not restored")
	}
	policyJob(t, s, func(q *request) { q.exec(`UPDATE tasks SET manually_created=false WHERE id=$1`, task["id"]) })
	if len(workflowRecords(list()["items"])) != 0 {
		t.Fatal("unknown creator treated as owner")
	}
	payload["request_id"] = newID()
	payload["revision"] = list()["revision"]
	call(t, s, "POST", actionPath, payload, 409)
}

func TestWorkflowActionAppearanceAndUnavailableRules(t *testing.T) {
	s := testServer(t)
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic other title"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "task", "action": M{"id": "conditional", "label": "Synthetic button", "primary": true, "on_check_failure": "disable", "checks": []M{{"path": "title", "operator": "contains", "value": "committee"}}}}
	id := workflowPublishObjectTest(t, s, g)
	list := func() M {
		return M(call(t, s, "GET", "/api/v1/workflow-actions?object_type=task&object_id="+str(task, "id"), nil, 200).(map[string]any))
	}
	response := list()
	items := workflowRecords(response["items"])
	if len(items) != 1 || items[0]["disabled"] != true || items[0]["primary"] != true {
		t.Fatal("inapplicable red button must remain visible but disabled", items)
	}
	call(t, s, "POST", "/api/v1/workflow-actions/"+id+"/conditional", M{"object_type": "task", "object_id": task["id"], "revision": response["revision"], "request_id": newID()}, 409)
	call(t, s, "PATCH", "/api/v1/tasks/"+str(task, "id"), M{"title": "Synthetic committee"}, 200)
	if items = workflowRecords(list()["items"]); len(items) != 1 || items[0]["disabled"] != false || items[0]["primary"] != true {
		t.Fatal("button must enable when all checks pass", items)
	}
	obj(g.Nodes[0].Parameters, "action")["on_check_failure"] = "hide"
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic conditional button", "revision": 2, "graph": g}, 200)
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 3}, 200)
	call(t, s, "PATCH", "/api/v1/tasks/"+str(task, "id"), M{"title": "Other title"}, 200)
	if len(workflowRecords(list()["items"])) != 0 {
		t.Fatal("hide policy must omit unavailable actions")
	}
}

func TestWorkflowActionPredicates(t *testing.T) {
	env := M{"title": "Synthetic Sample", "original": M{"count": 5, "ready": false, "state": "NEW"}, "creator": M{"name": "Synthetic Owner", "address": "owner@example.test"}, "actor": M{"names": []string{"Synthetic Owner"}, "addresses": []string{"owner@example.test"}}}
	for _, rule := range []M{
		{"path": "title", "operator": "matches", "value": "^synthetic .*", "ignore_case": true},
		{"path": "title", "operator": "starts_with", "value": "Synthetic"},
		{"path": "title", "operator": "ends_with", "value": "Sample"},
		{"path": "original.ready", "operator": "equals", "value": false},
		{"path": "original.count", "operator": "greater", "value": 4},
		{"path": "original.count", "operator": "less_or_equal", "value": 5},
		{"path": "original.state", "operator": "in", "value": []string{"NEW", "DONE"}},
		{"path": "original.state", "operator": "not_in", "value": []string{"DONE"}},
		{"path": "creator", "operator": "is_me"},
		{"path": "original.absent", "operator": "not_exists"},
	} {
		if !workflowActionCheck(rule, env) {
			t.Fatal("expected true", rule)
		}
	}
	for _, rule := range []M{
		{"path": "title", "operator": "matches", "value": "["},
		{"path": "original.absent", "operator": "not_equals", "value": "x"},
		{"path": "original.count", "operator": "greater", "value": "invalid"},
		{"path": "title", "operator": "unknown", "value": "Synthetic Sample"},
	} {
		if workflowActionCheck(rule, env) {
			t.Fatal("expected false", rule)
		}
	}
	env["creator"] = M{"name": "Synthetic Owner", "address": "other@example.test"}
	if workflowActionCheck(M{"path": "creator", "operator": "is_me"}, env) {
		t.Fatal("address mismatch ignored")
	}
}

func TestWorkflowTriggerActionValidationAndLegacyMigration(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Actions = []M{{"id": "legacy", "label": "Synthetic legacy action", "object_types": []string{"task"}, "node": "step-0"}}
	migrated := workflowActionEditorGraph(g)
	if len(migrated.Actions) != 0 || len(migrated.Nodes) != 3 || len(obj(migrated.Nodes[2].Parameters, "action")) == 0 || workflowMatches(migrated.Nodes[2], "task", "application") {
		t.Fatal("legacy action not moved to manual trigger")
	}
	id := workflowTestDefinition(t, s, g)
	d := call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any)
	if len(workflowDecode(d["draft"]).Actions) != 0 {
		t.Fatal("editor still uses graph actions")
	}
	for _, rule := range []M{{"path": "title", "operator": "matches", "value": "["}, {"path": "title", "operator": "unknown", "value": "x"}, {"path": "title", "operator": "equals"}, {"path": "title", "operator": "in", "value": "wrong"}} {
		g = workflowLinear([]string{"core.trigger", "core.finish"})
		g.Nodes[0].Parameters = M{"object_type": "task", "action": M{"id": "invalid", "label": "Invalid action", "checks": []M{rule}}}
		if rule["operator"] == "unknown" {
			call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic action validation", "graph": g, "revision": d["draft_revision"]}, 422)
			continue
		}
		d = call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic action validation", "graph": g, "revision": d["draft_revision"]}, 200).(map[string]any)
		call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": d["draft_revision"]}, 422)
	}
}

func TestWorkflowActionAuthorAndObjectTypeCannotBeSpoofed(t *testing.T) {
	input := workflowEventEnvelope(M{"event_type": "email", "author": "Synthetic Owner", "author_address": "other@example.test", "subject": "Synthetic subject"})
	creator := workflowActionCreator(input)
	if creator["address"] != "other@example.test" {
		t.Fatal("author address was discarded", creator)
	}
	a := M{"object_types": []string{"email"}}
	if !workflowActionSupports(a, "event", input) {
		t.Fatal("email action missing in event card")
	}
	obj(input, "original")["event_type"] = "external_task"
	obj(input, "original")["raw_headers"] = M{"External-Task": M{"object_type": "merge_request"}}
	if workflowActionSupports(a, "email", input) {
		t.Fatal("claimed email type bypassed actual MR type")
	}
	if !workflowActionSupports(M{"object_types": []string{"merge_request"}}, "event", input) {
		t.Fatal("MR action missing in event card")
	}
	if !workflowActionSupports(M{"object_types": []string{"meeting_result"}}, "result", M{}) {
		t.Fatal("result alias mismatch")
	}
}

func TestWorkflowMeetingResultActionPublicationNotification(t *testing.T) {
	s := testServer(t)
	var result M
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "synthetic_results", "label": "Synthetic source", "source_type": "imap", "enabled": false})
		event := q.createEvent(M{"source_id": source["id"], "source_type": "imap", "external_id": "synthetic-result", "event_type": "meeting_transcript", "subject": "Synthetic meeting", "body": "Synthetic transcript", "occurred_at": "2026-01-01T10:00:00Z", "content_hash": "synthetic"})
		result = q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": event["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Synthetic result", "starts_at": "2026-01-01T10:00:00Z", "ends_at": "2026-01-01T10:30:00Z", "summary": "Synthetic summary"})
	})
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result", "action": M{"id": "synthetic_result_action", "label": "Synthetic result action", "checks": []M{}}}
	id := workflowTestDefinition(t, s, g)
	path := "/api/v1/workflow-actions?object_type=result&object_id=" + str(result, "id")
	customActionCount := func(list M) int {
		count := 0
		for _, action := range workflowRecords(list["items"]) {
			if action["workflow_id"] == id {
				count++
			}
		}
		return count
	}
	list := call(t, s, "GET", path, nil, 200).(map[string]any)
	if customActionCount(list) != 0 {
		t.Fatal("draft action was exposed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	listener, err := s.Pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Release()
	defer listener.Exec(context.Background(), "UNLISTEN *")
	if _, err = listener.Exec(ctx, "LISTEN improver_changes"); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/publish", M{"revision": 2}, 200)
	notification, err := listener.Conn().WaitForNotification(ctx)
	if err != nil || notification.Payload != "workflows" {
		t.Fatal("publication did not invalidate object actions", notification, err)
	}
	list = call(t, s, "GET", path, nil, 200).(map[string]any)
	if customActionCount(list) != 1 {
		t.Fatal("published result action missing", list)
	}
	call(t, s, "POST", "/api/v1/workflow-actions/"+id+"/synthetic_result_action", M{"object_type": "result", "object_id": result["id"], "revision": list["revision"], "request_id": newID()}, 202)
	// The live relay must forward definition invalidations to the browser too.
	ch := make(chan string, 1)
	s.live.mu.Lock()
	s.live.subscribers[ch] = true
	s.live.mu.Unlock()
	defer func() { s.live.mu.Lock(); delete(s.live.subscribers, ch); s.live.mu.Unlock() }()
	s.publish("workflows")
	select {
	case topic := <-ch:
		if topic != "workflows" {
			t.Fatal(topic)
		}
	default:
		t.Fatal("workflow topic was filtered out")
	}
}
