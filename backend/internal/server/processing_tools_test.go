package server

import (
	"context"
	"strings"
	"testing"
	"time"
)

func queueToolEvent(q *request, external, state, source, thread string) M {
	row := q.createEvent(M{"source_id": source, "source_type": "imap", "external_id": external, "event_type": "email", "subject": "Synthetic queue " + external, "body": "Original synthetic material " + external, "direction": "INCOMING", "participants": []M{}, "raw_headers": M{}, "thread_external_id": thread, "occurred_at": time.Now().Add(-time.Hour), "content_hash": external, "analysis_state": state})
	q.prepareSourceMailQueue(source)
	return q.get("communication_events", row["id"])
}
func queueToolSource(t *testing.T, s *Server, id string) {
	t.Helper()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": id, "label": "Synthetic queue source", "source_type": "imap", "enabled": false}, 201)
}
func queueToolError(t *testing.T, want int, fn func()) {
	t.Helper()
	defer func() {
		v := recover()
		e, ok := v.(apiError)
		if !ok || e.Status != want {
			t.Errorf("expected API error %d, got %v", want, v)
		}
	}()
	fn()
	t.Error("expected rejection")
}
func TestProcessingToolsStatusAndSnapshotRaceSafety(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	ids := map[string]string{}
	var snapshot string
	owner := M{"object_type": "test", "object_id": "synthetic-owner", "mode": "live"}
	policyJob(t, s, func(q *request) {
		for _, name := range []string{"clear", "changed", "locked", "active", "done"} {
			state := "PENDING"
			if name == "active" {
				state = "PROCESSING"
			}
			if name == "done" {
				state = "COMPLETED"
			}
			row := queueToolEvent(q, name, state, "synthetic-queue", "")
			ids[name] = str(row, "id")
		}
		q.insert("chat_requests", M{"query": "Synthetic active chat", "status": "PENDING"})
		status := q.processingQueueStatus(M{"queue": "all", "limit": 1})
		if !boolean(status, "truncated") || len(workflowRecords(status["items"])) != 1 || num(obj(obj(status, "queues"), "events"), "pending") != 3 {
			t.Fatal(status)
		}
		preview := q.processingClearPreview("events", owner)
		snapshot = str(preview, "snapshot_id")
		if num(preview, "selected") != 3 {
			t.Fatal(preview)
		}
	})
	locked, err := s.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback(context.Background())
	if _, err = locked.Exec(context.Background(), "SELECT id FROM communication_events WHERE id=$1 FOR UPDATE", ids["locked"]); err != nil {
		t.Fatal(err)
	}
	policyJob(t, s, func(q *request) {
		q.update("communication_events", ids["changed"], M{"content_hash": "new-revision", "body": "New synthetic material"})
		ids["new"] = str(queueToolEvent(q, "new", "PENDING", "synthetic-queue", ""), "id")
		result := q.processingClear(snapshot, owner)
		if num(result, "cleared") != 1 || num(result, "skipped") != 2 {
			t.Fatal(result)
		}
		row := q.get("communication_events", ids["clear"])
		if row["analysis_state"] != "CANCELLED" || !strings.HasPrefix(str(row, "body"), "Original synthetic") {
			t.Fatal("lost original", row)
		}
		if eventBlocksFollowing(EventCancelled, false) {
			t.Fatal("cancelled work blocks later messages")
		}
		for _, name := range []string{"changed", "locked", "new"} {
			if q.get("communication_events", ids[name])["analysis_state"] != "PENDING" {
				t.Fatal("changed work outside snapshot", name)
			}
		}
		if q.get("communication_events", ids["active"])["analysis_state"] != "PROCESSING" || q.get("communication_events", ids["done"])["analysis_state"] != "COMPLETED" {
			t.Fatal("active or finished work changed")
		}
		if num(q.one("SELECT count(*) AS n FROM chat_requests WHERE status='PENDING'"), "n") != 1 {
			t.Fatal("cancelled the chat itself")
		}
		if num(q.processingClear(snapshot, owner), "cleared") != 1 {
			t.Fatal("replay did not return saved result")
		}
		finished := q.processingQueueStatus(M{"queue": "events", "query": "done", "include_finished": true})
		if len(workflowRecords(finished["items"])) != 1 || workflowRecords(finished["items"])[0]["status"] != "COMPLETED" || num(obj(obj(finished, "queues"), "events"), "completed") != 1 {
			t.Fatal("completed work looks missing", finished)
		}
		cancelled := q.processingQueueStatus(M{"queue": "events", "query": "clear", "include_finished": true})
		if len(workflowRecords(cancelled["items"])) != 1 || workflowRecords(cancelled["items"])[0]["status"] != "CANCELLED" {
			t.Fatal(cancelled)
		}
		queueToolError(t, 409, func() { q.processingClear(snapshot, M{"object_type": "test", "object_id": "another-owner"}) })
	})
}

func TestProcessingPriorityPersistsAndKeepsDependenciesAndPause(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-a")
	queueToolSource(t, s, "synthetic-b")
	var a, b, c string
	policyJob(t, s, func(q *request) {
		a = str(queueToolEvent(q, "old", "PENDING", "synthetic-a", "a"), "id")
		b = str(queueToolEvent(q, "first", "PENDING", "synthetic-b", "b"), "id")
		c = str(queueToolEvent(q, "second", "PENDING", "synthetic-b", "b"), "id")
		q.update("communication_events", a, M{"occurred_at": time.Now().Add(-3 * time.Hour)})
		q.update("communication_events", b, M{"occurred_at": time.Now().Add(-2 * time.Hour)})
		q.update("communication_events", c, M{"occurred_at": time.Now().Add(-time.Hour), "next_analysis_at": time.Now().Add(time.Hour)})
		q.prepareSourceMailQueue("synthetic-a")
		q.prepareSourceMailQueue("synthetic-b")
		q.setProcessingPause(true)
		r := q.prioritizeProcessing("events", c)
		if r["status"] != "prioritized" || !boolean(r, "paused") || boolean(r, "started") {
			t.Fatal(r)
		}
		if q.get("communication_events", c)["next_analysis_at"] != nil {
			t.Fatal("retry delay retained")
		}
		rows := q.rows(eventClaimSQL(), false)
		if len(rows) != 1 || rows[0]["id"] != b {
			t.Fatal("priority bypassed thread dependency", rows)
		}
		q.prioritizeProcessing("events", a)
	})
	restarted := New(s.Pool, s.Config, s.Version)
	if restarted.processEvent(context.Background()) {
		t.Fatal("priority bypassed pause")
	}
	policyJob(t, restarted, func(q *request) {
		rows := q.rows(eventClaimSQL(), false)
		if len(rows) != 1 || rows[0]["id"] != a {
			t.Fatal("priority was lost across restart", rows)
		}
		q.update("communication_events", a, M{"analysis_state": "COMPLETED"})
		q.clearProcessingPriority("events", a)
		q.update("communication_events", b, M{"analysis_state": "COMPLETED"})
		q.clearProcessingPriority("events", b)
		rows = q.rows(eventClaimSQL(), false)
		if len(rows) != 1 || rows[0]["id"] != c {
			t.Fatal("later message was not promoted after dependency completed", rows)
		}
		q.update("communication_events", c, M{"analysis_state": "PROCESSING"})
		if q.prioritizeProcessing("events", c)["status"] != "running" {
			t.Fatal("active work was restarted")
		}
		q.setProcessingPause(false)
	})
}

func TestProcessingClearOtherQueuesAndNewThreadData(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	owner := M{"object_type": "test", "object_id": "synthetic-owner", "mode": "live"}
	policyJob(t, s, func(q *request) {
		e := queueToolEvent(q, "focused", "COMPLETED", "synthetic-queue", "")
		q.update("communication_events", e["id"], M{"analysis_result": M{"summary": "Saved synthetic result", "task_extraction": M{"status": "PENDING", "next_at": time.Now().Add(time.Hour)}}})
		p := q.processingClearPreview("task_extraction", owner)
		if num(p, "selected") != 1 {
			t.Fatal(p)
		}
		if num(q.processingClear(str(p, "snapshot_id"), owner), "cleared") != 1 {
			t.Fatal("focused work not cleared")
		}
		analysis := obj(q.get("communication_events", e["id"]), "analysis_result")
		if analysis["summary"] != "Saved synthetic result" || obj(analysis, "task_extraction")["status"] != "CANCELLED" {
			t.Fatal("saved analysis lost", analysis)
		}
		if q.prioritizeProcessing("task_extraction", str(e, "id"))["status"] != "prioritized" {
			t.Fatal("could not restore cancelled focused work")
		}
		q.workflowStartBackground("task_extraction.requested", "focused_tasks", str(e, "id"), q.get("communication_events", e["id"]))
		if num(q.processingClearPreview("task_extraction", owner), "selected") != 0 {
			t.Fatal("claimed focused work remained clearable")
		}

		thread := q.insert("conversation_threads", M{"source_id": "synthetic-queue", "source_type": "imap", "thread_external_id": "thread", "title": "Synthetic summary", "summary": "Saved summary", "first_event_at": time.Now(), "last_event_at": time.Now(), "topic_summary_status": "PENDING"})
		queueToolEvent(q, "thread-first", "COMPLETED", "synthetic-queue", "thread")
		// The saved structured summary is retained when new source data is indexed.
		q.update("conversation_threads", thread["id"], M{"summary": "Saved summary", "topic_summary_version": "saved-synthetic-version"})
		p = q.processingClearPreview("thread_topics", owner)
		// Source preparation also indexes the earlier focused message's thread.
		if num(p, "selected") != 2 || num(q.processingClear(str(p, "snapshot_id"), owner), "cleared") != 2 {
			t.Fatal("thread work not cleared", p)
		}
		if q.get("conversation_threads", thread["id"])["summary"] != "Saved summary" || len(q.rows(threadTopicsClaimSQL)) != 0 {
			t.Fatal("cleared summary restarted or disappeared")
		}
		queueToolEvent(q, "thread-new", "COMPLETED", "synthetic-queue", "thread")
		if len(q.rows(threadTopicsClaimSQL)) != 1 {
			t.Fatal("new messages did not schedule new work")
		}

		event := queueToolEvent(q, "meeting", "COMPLETED", "synthetic-queue", "")
		meeting := q.insert("meetings", M{"source_id": "synthetic-queue", "external_uid": "synthetic-meeting", "source_event_id": event["id"], "title": "Synthetic planning", "starts_at": time.Now().Add(time.Hour), "ends_at": time.Now().Add(2 * time.Hour), "all_day": false, "attendees": []M{}, "status": "CONFIRMED", "method": "REQUEST", "last_event_at": time.Now()})
		q.insert("meeting_contexts", M{"meeting_id": meeting["id"], "status": "PENDING", "summary": "Saved context", "meeting_fingerprint": "synthetic", "requested_at": time.Now()})
		p = q.processingClearPreview("contexts", owner)
		if num(q.processingClear(str(p, "snapshot_id"), owner), "cleared") != 1 {
			t.Fatal("context not cleared", p)
		}
		row := q.one("SELECT * FROM meeting_contexts WHERE meeting_id=$1", meeting["id"])
		if row["summary"] != "Saved context" || row["requested_at"] != nil || row["status"] != "CANCELLED" {
			t.Fatal(row)
		}
		if q.prioritizeProcessing("contexts", str(meeting, "id"))["status"] != "prioritized" {
			t.Fatal("context could not be restored")
		}
	})
}

func TestProcessingToolsValidateAndSimulateWithoutMutations(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	policyJob(t, s, func(q *request) {
		e := queueToolEvent(q, "simulated", "PENDING", "synthetic-queue", "")
		for _, test := range []struct {
			id   string
			args M
		}{
			{"status", M{}}, {"prioritize", M{"queue": "events", "id": e["id"]}},
			{"clear_preview", M{"queue": "all"}}, {"clear", M{"snapshot_id": newID()}}, {"pause", M{"paused": true}}, {"force", M{}},
		} {
			env := M{"context": M{}}
			state, _ := q.executeProcessingTool(workflowNode{Type: "core.processing." + test.id, Parameters: test.args}, env, M{}, M{"mode": "simulation", "object_type": "test"})
			if state != "COMPLETED" || obj(obj(env, "context"), "tool_result")["status"] != "simulated" {
				t.Fatal(test.id, env)
			}
		}
		if q.processingPaused() || num(q.one("SELECT count(*) AS n FROM wf_sessions WHERE id LIKE 'processing-%'"), "n") != 0 || q.get("communication_events", e["id"])["analysis_state"] != "PENDING" {
			t.Fatal("simulation changed live data")
		}
		queueToolError(t, 422, func() {
			q.executeProcessingTool(workflowNode{Type: "core.processing.prioritize", Parameters: M{"queue": "events", "id": "invented"}}, M{"context": M{}}, M{}, M{"mode": "live", "object_type": "test"})
		})
		p := q.processingClearPreview("events", M{"object_type": "test"})
		plan := obj(q.wfOne("SELECT view FROM wf_sessions WHERE id=$1", "processing-clear:"+str(p, "snapshot_id")), "view")
		plan["expires_at"] = time.Now().Add(-time.Second)
		q.wfExec("UPDATE wf_sessions SET view=$2 WHERE id=$1", "processing-clear:"+str(p, "snapshot_id"), workflowJSON(plan))
		queueToolError(t, 409, func() { q.processingClear(str(p, "snapshot_id"), M{"object_type": "test"}) })
	})
}

func TestChatDiscoversAndUsesProcessingStatusTool(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	policyJob(t, s, func(q *request) { queueToolEvent(q, "status", "PENDING", "synthetic-queue", "") })
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.processing.status"}}
		}
		if len(observations) == 1 {
			return M{"action": "call", "tool_id": "core.processing.status", "arguments": M{"queue": "events"}}
		}
		value := obj(observations[1], "result")
		if num(obj(obj(value, "queues"), "events"), "pending") != 1 {
			t.Error("chat did not receive actual queue status", value)
		}
		return M{"action": "answer", "answer": "В очереди ожидает одно задание."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Покажи статус очереди обработки писем."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 40)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" || !strings.Contains(str(result, "answer"), "одно задание") {
		t.Fatal(result["status"], result["error"])
	}
}

func TestProcessingClearSnapshotIsBoundedAndReplayCannotClearRemainingWork(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state)
   SELECT gen_random_uuid(),'synthetic-queue','imap','synthetic-'||n,'email','INCOMING','Synthetic batch','Original material','[]','{}',now(),'synthetic-'||n,'PENDING' FROM generate_series(1,1002) n`)
		owner := M{"object_type": "test", "object_id": "batch"}
		p := q.processingClearPreview("events", owner)
		if num(p, "selected") != 1000 || num(p, "total") != 1002 || !boolean(p, "truncated") {
			t.Fatal(p)
		}
		r := q.processingClear(str(p, "snapshot_id"), owner)
		if num(r, "cleared") != 1000 || !boolean(r, "truncated") {
			t.Fatal(r)
		}
		q.processingClear(str(p, "snapshot_id"), owner)
		if num(q.one("SELECT count(*) AS n FROM communication_events WHERE analysis_state='PENDING'"), "n") != 2 {
			t.Fatal("snapshot replay cleared more work")
		}
	})
}

func TestProcessingClearUsesDurableReviewBeforeChangingQueue(t *testing.T) {
	for _, decision := range []string{"APPROVED", "REJECTED"} {
		t.Run(decision, func(t *testing.T) {
			s := testServer(t)
			queueToolSource(t, s, "synthetic-queue")
			var id string
			policyJob(t, s, func(q *request) { id = str(queueToolEvent(q, "review", "PENDING", "synthetic-queue", ""), "id") })
			g := workflowLinear([]string{"core.trigger", "core.processing.clear_preview", "core.processing.clear", "core.finish"})
			g.Nodes[0].Parameters = M{"object_type": "chat"}
			g.Nodes[1].Parameters = M{"queue": "events"}
			g.Nodes[2].Parameters = M{"snapshot_id": "=context.tool_result.snapshot_id"}
			g.Nodes[2].Settings = M{"require_review": true}
			runID := startStandaloneToolRun(t, s, g)
			pumpToolWorkflow(t, s, 12)
			var review M
			policyJob(t, s, func(q *request) {
				if q.get("communication_events", id)["analysis_state"] != "PENDING" {
					t.Fatal("cleared before approval")
				}
				review = q.wfOne("SELECT * FROM wf_reviews WHERE state='PENDING'")
				args := obj(obj(obj(obj(review, "envelope"), "context"), "proposed_action"), "arguments")
				if !validUUID(str(args, "snapshot_id")) {
					t.Fatal("review is not bound to a concrete snapshot")
				}
			})
			call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": decision, "revision": review["revision"]}, 200)
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 12)
			policyJob(t, restarted, func(q *request) {
				expected := "PENDING"
				if decision == "APPROVED" {
					expected = "CANCELLED"
				}
				if q.get("communication_events", id)["analysis_state"] != expected {
					t.Fatal("review decision was not respected", decision)
				}
				run := q.wfOne("SELECT * FROM wf_runs WHERE id=$1", runID)
				if decision == "APPROVED" && run["state"] != "COMPLETED" {
					t.Fatal(run["state"])
				}
			})
		})
	}
}

func TestProcessingClearChatHistoryStaysCancelledUntilNewMessages(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	policyJob(t, s, func(q *request) {
		thread := q.insert("conversation_threads", M{"source_id": "synthetic-queue", "source_type": "imap", "thread_external_id": "chat", "title": "Synthetic source chat", "summary": "Saved synthetic overview", "first_event_at": time.Now().Add(-time.Hour), "last_event_at": time.Now(), "topic_summary_status": "PENDING"})
		values := M{"source_id": "synthetic-queue", "source_type": "imap", "external_id": "old-chat", "event_type": "message", "subject": "Synthetic source chat", "body": "Original synthetic message", "direction": "INCOMING", "participants": []M{}, "raw_headers": M{}, "thread_external_id": "chat", "occurred_at": time.Now().Add(-time.Hour), "content_hash": "old", "analysis_state": "PENDING"}
		old := q.createEvent(values)
		owner := M{"object_type": "test", "object_id": "clear-chat"}
		preview := q.processingClearPreview("thread_topics", owner)
		if num(q.processingClear(str(preview, "snapshot_id"), owner), "cleared") != 1 {
			t.Fatal(preview)
		}
		old = q.get("communication_events", old["id"])
		if old["analysis_state"] != "CANCELLED" || old["body"] != "Original synthetic message" {
			t.Fatal("original was deleted or falsely marked successful")
		}
		if len(q.rows(threadTopicsClaimSQL)) != 0 || num(obj(obj(q.processingQueueStatus(M{}), "queues"), "thread_topics"), "pending") != 0 {
			t.Fatal("old source chat was queued again")
		}
		values["external_id"] = "new-chat"
		values["occurred_at"] = time.Now().Add(time.Minute)
		values["content_hash"] = "new"
		q.createEvent(values)
		q.update("conversation_threads", thread["id"], M{"last_event_at": time.Now().Add(time.Minute)})
		if len(q.rows(threadTopicsClaimSQL)) != 1 || num(obj(obj(q.processingQueueStatus(M{}), "queues"), "thread_topics"), "pending") != 1 {
			t.Fatal("new source message did not resume cancelled history")
		}
		_ = q.processingStatus()
	})
}

func TestProcessingClearThreadDoesNotWaitForLockedSourceMessage(t *testing.T) {
	s := testServer(t)
	queueToolSource(t, s, "synthetic-queue")
	var eventID string
	policyJob(t, s, func(q *request) {
		q.insert("conversation_threads", M{"source_id": "synthetic-queue", "source_type": "imap", "thread_external_id": "locked-chat", "title": "Synthetic locked source", "first_event_at": time.Now(), "last_event_at": time.Now(), "topic_summary_status": "PENDING"})
		event := queueToolEvent(q, "locked-message", "PENDING", "synthetic-queue", "locked-chat")
		eventID = str(event, "id")
		q.update("communication_events", eventID, M{"event_type": "message"})
	})
	locked, err := s.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback(context.Background())
	if _, err = locked.Exec(context.Background(), "SELECT id FROM communication_events WHERE id=$1 FOR UPDATE", eventID); err != nil {
		t.Fatal(err)
	}
	policyJob(t, s, func(q *request) {
		q.exec("SET LOCAL statement_timeout='2s'")
		owner := M{"object_type": "test", "object_id": "locked-source"}
		preview := q.processingClearPreview("thread_topics", owner)
		if num(q.processingClear(str(preview, "snapshot_id"), owner), "cleared") != 1 {
			t.Fatal(preview)
		}
		if q.get("communication_events", eventID)["analysis_state"] != "PENDING" {
			t.Fatal("changed locked source")
		}
		if len(q.rows(threadTopicsClaimSQL)) != 0 {
			t.Fatal("cancelled thread restarted")
		}
	})
}

func TestChatProcessingClearUsesPreviewAndMutationPolicy(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		name := "denied"
		if allowed {
			name = "allowed"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			queueToolSource(t, s, "synthetic-queue")
			var id string
			goalChecks := 0
			policyJob(t, s, func(q *request) { id = str(queueToolEvent(q, "chat-clear", "PENDING", "synthetic-queue", ""), "id") })
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				obs := workflowRecords(input["observations"])
				switch len(obs) {
				case 0:
					return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.processing.clear_preview"}}
				case 1:
					return M{"action": "call", "tool_id": "core.processing.clear_preview", "arguments": M{"queue": "events"}}
				case 2:
					return M{"action": "call", "tool_id": "core.processing.clear", "arguments": M{"snapshot_id": obj(obs[1], "result")["snapshot_id"]}}
				default:
					if allowed {
						if num(obj(obs[2], "result"), "cleared") != 1 {
							t.Error("missing actual clearance result", obs[2])
						}
						return M{"action": "answer", "answer": "Снято одно ожидающее задание."}
					}
					return M{"action": "answer", "answer": "Очистка отклонена правилами.", "completion": M{"status": "blocked", "basis": "Действие отклонено проверкой разрешений."}}
				}
			}, nil, func(input M) any {
				goalChecks++
				permissions := []M{}
				if allowed {
					permissions = append(permissions, M{"flag": "app_admin", "quote": "Очисти ожидающую очередь", "require_review": false})
				}
				return M{"faithful": true, "issues": []string{}, "permissions": permissions}
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Очисти ожидающую очередь анализа писем."}, 202).(map[string]any))
			s.processChat(context.Background())
			pumpToolWorkflow(t, s, 50)
			result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if goalChecks < 1 || result["status"] != "COMPLETED" {
				t.Fatal("chat queue tool did not complete through the permission flag", goalChecks, result["status"], result["error"])
			}
			policyJob(t, s, func(q *request) {
				expected := "PENDING"
				if allowed {
					expected = "CANCELLED"
				}
				if q.get("communication_events", id)["analysis_state"] != expected {
					t.Fatal("mutation policy was not respected")
				}
			})
		})
	}
}
