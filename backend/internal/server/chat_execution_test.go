package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestObjectChatLoadsTrustedContextAndSeparatesSessions(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic object", "description": "Synthetic constraints"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	if session["title"] != task["title"] {
		t.Fatal("object session must use task title", session["title"])
	}
	if session["context_type"] != "task" {
		t.Fatal("object binding missing")
	}
	general := call(t, s, "GET", "/api/v1/chat/sessions", nil, 200).([]any)
	if len(general) != 0 {
		t.Fatal("object chat leaked into general scope")
	}
	all := call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true&scope=common", nil, 200).([]any)
	if len(all) != 1 || M(all[0].(map[string]any))["id"] != session["id"] {
		t.Fatal("contextual session missing from unified chat list", all)
	}
	empty := call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true&scope=all", nil, 200).([]any)
	if len(empty) != 0 {
		t.Fatal("object sessions bypassed project scope")
	}
	list := call(t, s, "GET", "/api/v1/chat/sessions?context_type=task&context_id="+str(task, "id"), nil, 200).([]any)
	if len(list) != 1 {
		t.Fatal("bound chat not found")
	}
	// Existing generic titles must also resolve in the unified list and direct read.
	policySQL(t, s, "UPDATE chat_sessions SET title='Чат по объекту' WHERE id=$1", session["id"])
	current := M(call(t, s, "GET", "/api/v1/chat/sessions/"+str(session, "id"), nil, 200).(map[string]any))
	if current["title"] != task["title"] {
		t.Fatal("legacy generic session title remained", current["title"])
	}
	unified := call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true", nil, 200).([]any)
	if M(unified[0].(map[string]any))["title"] != task["title"] {
		t.Fatal("unified session list lost object title")
	}
	chatWorkflowModel(t, s, func(input M) any {
		if obj(obj(input, "object_context"), "data")["title"] != "Synthetic object" {
			t.Error("trusted object absent")
		}
		return M{"action": "answer", "answer": "Контекст объекта получен."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Расскажи о текущем объекте"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 10)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal(row["status"], row["error"])
	}
	call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": newID()}, 404)
}
func TestDynamicChatAwaitsCorrelatedRepliesAcrossRestart(t *testing.T) {
	var sent atomic.Int64
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		if strings.Contains(body, "<m:CreateItem ") {
			sent.Add(1)
		}
		workflowMailSOAP(w, body)
	})
	var modelCalls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		modelCalls.Add(1)
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			return M{"action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Synthetic availability", "body": "Please suggest a time.", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
		}
		if len(obs) == 1 {
			return M{"action": "call", "tool_id": "core.people.wait", "arguments": M{"request_id": obj(obs[0], "result")["request_id"], "mode": "all"}}
		}
		result := obj(obs[1], "result")
		if len(workflowRecords(result["replies"])) != 1 || !boolean(result, "complete") {
			t.Error("reply result invalid")
		}
		return M{"action": "answer", "answer": "Ответ участника получен."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Запроси варианты у recipient@example.test и дождись ответа"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 10)
	s.dispatchWorkflowMail(context.Background())
	pumpToolWorkflow(t, s, 15)
	if sent.Load() != 1 {
		policyJob(t, s, func(q *request) {
			t.Log(q.wfRows(`SELECT node_id,state,error,operation FROM wf_steps ORDER BY created_at`))
		})
		t.Fatal("mail not sent exactly once", sent.Load())
	}
	before := modelCalls.Load()
	var correspondence M
	policyJob(t, s, func(q *request) { correspondence = q.wfOne(`SELECT * FROM workflow_correspondence LIMIT 1`) })
	restarted := New(s.Pool, s.Config, s.Version)
	for i := 0; i < 3; i++ {
		policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state='WAITING_TIME'`)
		pumpToolWorkflow(t, restarted, 10)
	}
	if modelCalls.Load() != before {
		t.Fatal("waiting consumed model calls")
	}
	subject := "Re: Synthetic [" + str(correspondence, "token") + "]"
	call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_mail", "source_type": "exchange", "event_type": "email", "direction": "INCOMING", "external_id": "unrelated", "subject": subject, "author": "other@example.test", "body": "Unrelated sender", "occurred_at": time.Now().Format(time.RFC3339Nano)}, 202)
	policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state='WAITING_TIME'`)
	pumpToolWorkflow(t, restarted, 8)
	if modelCalls.Load() != before {
		t.Fatal("unrelated sender woke model")
	}
	call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_mail", "source_type": "exchange", "event_type": "email", "direction": "INCOMING", "external_id": "reply", "subject": subject, "author": "recipient@example.test", "body": "Tomorrow morning is possible.", "occurred_at": time.Now().Format(time.RFC3339Nano)}, 202)
	policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state='WAITING_TIME'`)
	pumpToolWorkflow(t, restarted, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal(row["status"], row["error"])
	}
	if sent.Load() != 1 {
		t.Fatal("message repeated after restart")
	}
	progress := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
	if len(workflowRecords(progress["activity"])) < 4 {
		t.Fatal("durable history absent")
	}
}
func TestDynamicChatParallelReviewPauseAndClarification(t *testing.T) {
	s := testServer(t)
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		n := calls.Add(1)
		if n == 1 {
			return M{"action": "parallel", "plan": []string{"Collect two decisions", "Combine answers"}, "calls": []M{{"tool_id": "core.review", "arguments": M{"title": "Synthetic first", "answer_mode": "text"}}, {"tool_id": "core.review", "arguments": M{"title": "Synthetic second", "answer_mode": "text"}}}}
		}
		updates := workflowRecords(input["user_updates"])
		if len(updates) != 3 || str(updates[0], "text") != "Synthetic answer" || str(updates[1], "text") != "Synthetic answer" || str(updates[2], "text") != "Use both answers" {
			t.Error("clarifications were lost, duplicated or reordered", updates)
		}
		return M{"action": "answer", "answer": "Оба ответа учтены."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Collect independent decisions"}, 202).(map[string]any))
	id := str(turn, "id")
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	progress := M(call(t, s, "GET", "/api/v1/chat/requests/"+id+"/execution", nil, 200).(map[string]any))
	reviews := workflowRecords(progress["reviews"])
	if len(reviews) != 2 {
		t.Fatal("parallel branches absent", len(reviews))
	}
	call(t, s, "POST", "/api/v1/chat/requests/"+id+"/control", M{"action": "pause"}, 200)
	for _, r := range reviews {
		call(t, s, "POST", "/api/v1/review/"+str(r, "id")+"/decision", M{"status": "APPROVED", "revision": r["revision"], "text": "Synthetic answer"}, 200)
		call(t, s, "POST", "/api/v1/review/"+str(r, "id")+"/decision", M{"status": "APPROVED", "revision": r["revision"], "text": "Synthetic answer"}, 200)
	}
	before := calls.Load()
	pumpToolWorkflow(t, s, 10)
	if calls.Load() != before {
		t.Fatal("paused execution progressed")
	}
	call(t, s, "POST", "/api/v1/chat/requests/"+id+"/control", M{"action": "update", "text": "Use both answers"}, 200)
	call(t, s, "POST", "/api/v1/chat/requests/"+id+"/control", M{"action": "resume"}, 200)
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal(row["status"], row["error"])
	}
}
func TestAIInstructionsPersistWithoutReplacingSettings(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": "Synthetic meetings require review."}, 200)
	got := M(call(t, s, "GET", "/api/v1/admin/ai-instructions", nil, 200).(map[string]any))
	if got["text"] != "Synthetic meetings require review." {
		t.Fatal("instructions lost")
	}
	updated := M(call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"important_enabled": true}, 200).(map[string]any))
	if updated["text"] != got["text"] || updated["important_enabled"] != true {
		t.Fatal("changing importance must preserve instructions", updated)
	}
	config := M(call(t, s, "GET", "/api/v1/ui/config", nil, 200).(map[string]any))
	if config["important_enabled"] != true {
		t.Fatal("important tab must be enabled", config)
	}
	updated = M(call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": "Updated synthetic rules."}, 200).(map[string]any))
	if updated["text"] != "Updated synthetic rules." || updated["important_enabled"] != true {
		t.Fatal("changing instructions must preserve importance", updated)
	}
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"important_enabled": false}, 200)
	config = M(call(t, s, "GET", "/api/v1/ui/config", nil, 200).(map[string]any))
	if config["important_enabled"] != false {
		t.Fatal("important tab must be disabled", config)
	}
	policyJob(t, s, func(q *request) {
		if len(obj(q.settings(), "llm")) == 0 {
			t.Error("existing settings replaced")
		}
	})
}

func TestDynamicRulesChangeStopsApprovedPendingMail(t *testing.T) {
	var sent atomic.Int64
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		sent.Add(1)
		workflowMailSOAP(w, string(must(io.ReadAll(r.Body))))
	})
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": "Require approval before sending synthetic mail."}, 200)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["tool"] != nil {
			return M{"allowed": true, "require_review": true, "reason": "Approval required"}
		}
		if len(workflowRecords(input["observations"])) > 0 {
			return M{"action": "answer", "answer": "Условия изменились, отправка остановлена."}
		}
		return M{"action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Synthetic request", "body": "Synthetic body", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Запроси ответ у recipient@example.test"}, 202).(map[string]any))
	id := str(turn, "id")
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	progress := M(call(t, s, "GET", "/api/v1/chat/requests/"+id+"/execution", nil, 200).(map[string]any))
	reviews := workflowRecords(progress["reviews"])
	if len(reviews) != 1 {
		t.Fatal("required gate missing", progress)
	}
	call(t, s, "PUT", "/api/v1/admin/ai-instructions", M{"text": "Do not send any synthetic mail."}, 200)
	r := reviews[0]
	call(t, s, "POST", "/api/v1/review/"+str(r, "id")+"/decision", M{"status": "APPROVED", "revision": r["revision"]}, 200)
	pumpToolWorkflow(t, s, 20)
	s.dispatchWorkflowMail(context.Background())
	if sent.Load() != 0 {
		t.Fatal("stale approved action was sent")
	}
}
func TestNewObjectCountsIncludeUnloadedItemsAndPersistReviewSeen(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic unread task"}, 201).(map[string]any))
	policySQL(t, s, `UPDATE tasks SET viewed_at=NULL WHERE id=$1`, task["id"])
	review := M(call(t, s, "POST", "/api/v1/review", M{"category": "other", "title": "Synthetic review", "payload": M{"value": "example"}}, 201).(map[string]any))
	counts := M(call(t, s, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
	if num(counts, "tasks") != 1 || num(counts, "review") != 1 {
		t.Fatal(counts)
	}
	call(t, s, "GET", "/api/v1/review/"+str(review, "id"), nil, 200)
	counts = M(call(t, s, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
	if num(counts, "review") != 1 {
		t.Fatal("background GET acknowledged review")
	}
	call(t, s, "PUT", "/api/v1/review/"+str(review, "id")+"/viewed", nil, 200)
	call(t, s, "PUT", "/api/v1/tasks/"+str(task, "id")+"/viewed", nil, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	counts = M(call(t, restarted, "GET", "/api/v1/ui/new-counts", nil, 200).(map[string]any))
	if num(counts, "tasks") != 0 || num(counts, "review") != 0 {
		t.Fatal(counts)
	}
	item := M(call(t, s, "GET", "/api/v1/review/"+str(review, "id"), nil, 200).(map[string]any))
	if item["status"] != "PENDING" {
		t.Fatal("viewing approved the review")
	}
	call(t, s, "PUT", "/api/v1/review/"+newID()+"/viewed", nil, 404)
}

func TestDynamicWaitTimeoutAndUserInterruption(t *testing.T) {
	for _, mode := range []string{"timeout", "interrupt", "clarify"} {
		t.Run(mode, func(t *testing.T) {
			var sent, decisions, controls atomic.Int64
			s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				if strings.Contains(body, "<m:CreateItem ") {
					sent.Add(1)
				}
				workflowMailSOAP(w, body)
			})
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "execution_control") {
					controls.Add(1)
					ids := []string{}
					if mode == "interrupt" {
						for _, w := range workflowRecords(input["active_waits"]) {
							ids = append(ids, str(w, "id"))
						}
					}
					action := "update"
					if mode == "interrupt" {
						action = "interrupt_wait"
					}
					return M{"action": action, "step_ids": ids, "reply": "Условия ожидания проверены."}
				}
				decisions.Add(1)
				obs := workflowRecords(input["observations"])
				if len(obs) == 0 {
					return M{"action": "call", "tool_id": "core.people.request", "arguments": M{"to": []string{"recipient@example.test", "second@example.test"}, "subject": "Synthetic response request", "body": "Synthetic question", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
				}
				if len(obs) == 1 {
					return M{"action": "call", "tool_id": "core.people.wait", "arguments": M{"request_id": obj(obs[0], "result")["request_id"]}}
				}
				result := obj(obs[1], "result")
				if len(workflowRecords(result["replies"])) != 1 || len(stringsArray(result["missing"])) != 1 || boolean(result, "complete") {
					t.Errorf("partial results lost: %v", result)
				}
				if boolean(result, "interrupted") != (mode == "interrupt") || boolean(result, "timed_out") != (mode != "interrupt") {
					t.Errorf("wrong completion reason: %v", result)
				}
				return M{"action": "answer", "answer": "Продолжаю с полученным ответом."}
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Запроси ответы recipient@example.test и second@example.test"}, 202).(map[string]any))
			s.processChat(context.Background())
			pumpToolWorkflow(t, s, 10)
			s.dispatchWorkflowMail(context.Background())
			pumpToolWorkflow(t, s, 15)
			var correspondence M
			policyJob(t, s, func(q *request) { correspondence = q.wfOne(`SELECT * FROM workflow_correspondence LIMIT 1`) })
			call(t, s, "POST", "/api/v1/events", M{"source_id": "synthetic_mail", "source_type": "exchange", "event_type": "email", "direction": "INCOMING", "external_id": "partial", "subject": "Re: [" + str(correspondence, "token") + "]", "author": "recipient@example.test", "body": "Synthetic partial reply", "occurred_at": time.Now().Format(time.RFC3339Nano)}, 202)
			if mode != "timeout" {
				command := "Продолжай ждать, учитывай только рабочие часы"
				if mode == "interrupt" {
					command = "Больше не жди остальных, продолжай с тем, что уже ответили"
				}
				redirected := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": command}, 202).(map[string]any))
				if redirected["id"] != turn["id"] {
					policyJob(t, s, func(q *request) {
						t.Log(q.rows(`SELECT id,status,session_id,control_state FROM chat_requests`))
						t.Log(q.wfRows(`SELECT s.node_id,s.state,s.error,s.operation,r.state AS run_state,r.object_type,r.object_id,r.graph FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id`))
						t.Log(q.chatActiveWaits(str(turn, "id")))
					})
					t.Fatal("command queued behind wait")
				}
				s.processChatControls(context.Background())
				pumpToolWorkflow(t, s, 15)
				if controls.Load() != 1 {
					t.Fatal("command not interpreted exactly once", controls.Load())
				}
				if mode == "clarify" && decisions.Load() != 2 {
					t.Fatal("clarification interrupted waiting")
				}
			}
			if mode != "interrupt" {
				policySQL(t, s, `UPDATE workflow_correspondence SET deadline=now()-interval '1 second'`)
			}
			restarted := New(s.Pool, s.Config, s.Version)
			policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state='WAITING_TIME'`)
			pumpToolWorkflow(t, restarted, 20)
			result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if result["status"] != "COMPLETED" {
				policyJob(t, s, func(q *request) {
					t.Log(q.rows(`SELECT kind,title,left(details::text,400) AS details FROM chat_activity WHERE request_id=$1 ORDER BY id DESC LIMIT 14`, turn["id"]))
				})
				t.Fatal("wait did not finish", result["status"], result["error"])
			}
			if sent.Load() != 1 {
				t.Fatal("request sent again", sent.Load())
			}
		})
	}
}

func TestThreadObjectChatReadsBoundHistoryInPages(t *testing.T) {
	s := testServer(t)
	var thread M
	policyJob(t, s, func(q *request) {
		for _, source := range []string{"synthetic_thread", "synthetic_other"} {
			q.insert("communication_sources", M{"id": source, "label": "Synthetic source", "source_type": "imap", "enabled": false})
			for i := 0; i < 33; i++ {
				event := q.createEvent(M{"source_id": source, "source_type": "plugin", "event_type": "message", "external_id": fmt.Sprint(i), "thread_external_id": "shared-external-id", "subject": "Synthetic conversation", "author": "sender@example.test", "participants": []M{{"name": "Synthetic Sender", "address": "sender@example.test", "role": "from"}}, "direction": "INCOMING", "body": fmt.Sprintf("%s message %02d", source, i), "content_hash": fmt.Sprint(i), "occurred_at": time.Now().Add(time.Duration(i-40) * time.Minute)})
				if i == 32 {
					q.update("communication_events", event["id"], M{"analysis_state": "IGNORED"})
				}
				q.rebuildThread(event, M{})
			}
		}
		thread = q.one(`SELECT * FROM conversation_threads WHERE source_id='synthetic_thread'`)
		q.update("conversation_threads", thread["id"], M{"summary": "Synthetic summary", "topics": []M{{"topic": "Synthetic topic"}}})
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "thread", "context_id": thread["id"]}, 201).(map[string]any))
	if session["context_type"] != "thread" {
		t.Fatal("thread binding lost")
	}
	chatWorkflowModel(t, s, func(input M) any {
		data := obj(obj(input, "object_context"), "data")
		events := workflowRecords(data["events"])
		if data["summary"] != "Synthetic summary" || len(events) != 30 || !boolean(data, "has_more_events") || num(data, "next_offset") != 30 || num(data, "event_count") != 32 {
			t.Error("thread context incomplete", pick(data, "summary", "event_count", "has_more_events", "next_offset"))
		}
		if len(events) > 0 && (events[0]["body"] != "synthetic_thread message 31" || obj(events[0], "sender")["address"] != "sender@example.test") {
			t.Error("wrong source, visibility, order or sender")
		}
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			return M{"action": "call", "tool_id": "core.context.refresh", "arguments": M{"events_offset": 30, "events_limit": 30}}
		}
		older := obj(obj(obs[0], "result"), "data")
		history := workflowRecords(older["events"])
		if len(history) != 2 || boolean(older, "has_more_events") || older["next_offset"] != nil {
			t.Error("remaining history missing", pick(older, "event_count", "events_offset", "has_more_events"))
		} else if history[1]["body"] != "synthetic_thread message 00" {
			t.Error("wrong oldest message")
		}
		return M{"action": "answer", "answer": "История переписки прочитана."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай ранние сообщения этой переписки"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" {
		t.Fatal("thread conversation failed", result["status"], result["error"])
	}
	if len(call(t, s, "GET", "/api/v1/chat/sessions", nil, 200).([]any)) != 0 {
		t.Fatal("thread chat mixed with general chat")
	}
	call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "thread", "context_id": newID()}, 404)
}

func TestSingleChatComposerControlsPauseReviewAndCancel(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprint(cancel), func(t *testing.T) {
			s := testServer(t)
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "execution_control") {
					messages := stringsArray(input["new_messages"])
					command := messages[len(messages)-1]
					switch command {
					case "Pause synthetic process":
						return M{"action": "pause", "reply": "Приостановлено."}
					case "Resume synthetic process":
						return M{"action": "resume", "reply": "Продолжаю."}
					case "Cancel synthetic process":
						return M{"action": "cancel", "reply": "Выполнение отменено."}
					case "Unclear synthetic answer":
						review := workflowRecords(input["reviews"])[0]
						return M{"action": "reply", "reply": "Какой вариант выбрать?", "offer_review_id": review["id"]}
					case "Different synthetic answer":
						return M{"action": "reply", "reply": "Уточните требуемый результат."}
					case "Choose second variant":
						review := workflowRecords(input["reviews"])[0]
						return M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "selected_ids": []string{"second"}, "reply": "Выбран второй вариант."}
					}
					t.Error("unexpected control message", command)
				}
				if len(workflowRecords(input["observations"])) == 0 {
					return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Synthetic choice", "answer_mode": "single", "options": []M{{"id": "first", "label": "First variant", "value": "first"}, {"id": "second", "label": "Second variant", "value": "second"}}}}
				}
				return M{"action": "answer", "answer": "Второй вариант применён."}
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Ask me to choose a synthetic variant"}, 202).(map[string]any))
			s.processChat(context.Background())
			pumpToolWorkflow(t, s, 15)
			id := str(turn, "id")
			send := func(text string) {
				response := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any))
				if response["id"] != turn["id"] {
					t.Fatal("message did not steer active process")
				}
				if len(workflowRecords(response["suggestions"])) != 0 {
					t.Fatal("old choices remain after user reply")
				}
				if !s.processChatControls(context.Background()) {
					t.Fatal("control not handled")
				}
			}
			initial := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			if len(workflowRecords(initial["suggestions"])) != 2 {
				t.Fatal("initial answer choices missing")
			}
			send("Unclear synthetic answer")
			again := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			if len(workflowRecords(again["suggestions"])) != 2 {
				t.Fatal("model could not ask again")
			}
			send("Different synthetic answer")
			pumpToolWorkflow(t, s, 5)
			different := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			if len(workflowRecords(different["suggestions"])) != 0 {
				t.Fatal("old question automatically restored buttons")
			}
			send("Pause synthetic process")
			pumpToolWorkflow(t, s, 5)
			state := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			if state["control_state"] != "PAUSED" {
				t.Fatal("pause lost")
			}
			send("Resume synthetic process")
			if cancel {
				send("Cancel synthetic process")
			} else {
				send("Choose second variant")
				pumpToolWorkflow(t, s, 15)
			}
			state = M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			expected := "COMPLETED"
			if cancel {
				expected = "FAILED"
			}
			if state["status"] != expected {
				t.Fatal(state["status"], state["error"])
			}
			dialogue := workflowRecords(state["messages"])
			if len(dialogue) < 7 {
				t.Fatal("questions, corrections or replies absent", dialogue)
			}
			policyJob(t, s, func(q *request) {
				if len(workflowRecords(q.get("chat_requests", id)["user_updates"])) != 0 {
					t.Error("confirmation wrongly invalidated action conditions")
				}
				if !cancel {
					review := q.wfOne(`SELECT * FROM wf_reviews LIMIT 1`)
					if review["state"] != "APPROVED" || stringsArray(obj(review, "answer")["selected_ids"])[0] != "second" {
						t.Error("wrong review answer")
					}
				}
			})
		})
	}
}

func TestChatTextApprovalKeepsActionFresh(t *testing.T) {
	var sent atomic.Int64
	s, _, _ := workflowMailTestSetup(t, "", []any{}, func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		if strings.Contains(body, "<m:CreateItem ") {
			sent.Add(1)
		}
		workflowMailSOAP(w, body)
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			review := workflowRecords(input["reviews"])[0]
			return M{"action": "review", "review_id": review["id"], "revision": review["revision"], "status": "APPROVED", "reply": "Отправка согласована."}
		}
		if len(workflowRecords(input["observations"])) > 0 {
			return M{"action": "answer", "answer": "Запрос отправлен."}
		}
		return M{"action": "call", "tool_id": "core.people.request", "require_review": true, "arguments": M{"to": []string{"recipient@example.test"}, "subject": "Synthetic approval request", "body": "Synthetic question", "deadline": time.Now().Add(time.Hour).Format(time.RFC3339)}}
	}, nil, func(input M) any {
		return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": "send_mail", "quote": input["user_request"], "require_review": true}}}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Согласуй со мной запрос recipient@example.test и отправь его"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подтверждаю отправку указанного письма"}, 202)
	if !s.processChatControls(context.Background()) {
		t.Fatal("text confirmation not processed")
	}
	pumpToolWorkflow(t, s, 15)
	s.dispatchWorkflowMail(context.Background())
	pumpToolWorkflow(t, s, 15)
	if sent.Load() != 1 {
		t.Fatal("approved action was invalidated or duplicated", sent.Load())
	}
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" {
		t.Fatal(result["status"], result["error"])
	}
}

func TestChatCorrectionReplansPendingReview(t *testing.T) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			return M{"action": "update", "reply": "Учту новые условия и уточню выбор."}
		}
		title := "Synthetic original question"
		if len(workflowRecords(input["user_updates"])) > 0 {
			title = "Synthetic revised question"
		}
		return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": title, "answer_mode": "text"}}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подготовь синтетический выбор"}, 202)
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 15)
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Измени ограничения и предложи другие варианты"}, 202)
	s.processChatControls(context.Background())
	pumpToolWorkflow(t, s, 15)
	policyJob(t, s, func(q *request) {
		old := q.wfOne(`SELECT state FROM wf_reviews WHERE title='Synthetic original question'`)
		revised := q.wfRows(`SELECT state FROM wf_reviews WHERE title='Synthetic revised question'`)
		if old["state"] != "CANCELLED" || len(revised) != 1 || revised[0]["state"] != "PENDING" {
			t.Error("correction did not replan obsolete review", old, revised)
		}
	})
}

func TestChatAcceptsAnotherMessageWhileInterpretingControl(t *testing.T) {
	s := testServer(t)
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "execution_control") {
			if calls.Add(1) == 1 {
				close(entered)
				<-release
				return M{"action": "pause", "reply": "На паузе."}
			}
			if input["control_state"] != "PAUSED" {
				t.Error("new message lost preceding state")
			}
			return M{"action": "resume", "reply": "Продолжаю."}
		}
		return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Synthetic question", "answer_mode": "text"}}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Ask a synthetic question"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 12)
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Pause"}, 202)
	done := make(chan bool, 1)
	go func() { done <- s.processChatControls(context.Background()) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("model not called")
	}
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Resume"}, 202)
	}()
	select {
	case <-sent:
	case <-time.After(3 * time.Second):
		close(release)
		<-done
		t.Fatal("composer blocked behind LLM transaction")
	}
	close(release)
	if !<-done {
		t.Fatal("first message failed")
	}
	state := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if state["control_state"] != "INPUT_PENDING" || len(workflowRecords(state["suggestions"])) != 0 {
		t.Fatal("new reply was consumed or old choices reappeared")
	}
	if !s.processChatControls(context.Background()) {
		t.Fatal("second message lost")
	}
	state = M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if state["control_state"] != "RUNNING" {
		t.Fatal("second instruction not applied")
	}
}
