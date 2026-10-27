package server

import (
	"context"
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
	if session["context_type"] != "task" {
		t.Fatal("object binding missing")
	}
	general := call(t, s, "GET", "/api/v1/chat/sessions", nil, 200).([]any)
	if len(general) != 0 {
		t.Fatal("object chat leaked into general scope")
	}
	list := call(t, s, "GET", "/api/v1/chat/sessions?context_type=task&context_id="+str(task, "id"), nil, 200).([]any)
	if len(list) != 1 {
		t.Fatal("bound chat not found")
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
			return M{"action": "plan", "plan": []string{"Collect two decisions", "Combine answers"}}
		}
		if n == 2 {
			return M{"action": "parallel", "calls": []M{{"tool_id": "core.review", "arguments": M{"title": "Synthetic first", "answer_mode": "text"}}, {"tool_id": "core.review", "arguments": M{"title": "Synthetic second", "answer_mode": "text"}}}}
		}
		if len(workflowRecords(input["user_updates"])) != 1 {
			t.Error("clarification absent")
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
				if boolean(input, "wait_control") {
					controls.Add(1)
					ids := []string{}
					if mode == "interrupt" {
						for _, w := range workflowRecords(input["active_waits"]) {
							ids = append(ids, str(w, "id"))
						}
					}
					return M{"step_ids": ids, "reason": "Условия ожидания проверены."}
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
				t.Fatal("wait did not finish", result["status"], result["error"])
			}
			if sent.Load() != 1 {
				t.Fatal("request sent again", sent.Load())
			}
		})
	}
}
