package server

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDynamicChatNoProgressPausesAcrossRestart(t *testing.T) {
	for _, mode := range []string{"same_plan", "changing_plan", "repeated_search", "repeated_tool_search", "parallel_tool_search", "invalid_calls"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			var calls atomic.Int64
			var recover atomic.Bool
			var resumed atomic.Int64
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "execution_control") {
					return M{"action": "resume", "reply": "Продолжаю."}
				}
				n := calls.Add(1)
				if n > 1 && obj(input, "execution_progress")["last_action"] == nil {
					t.Error("previous decision absent from next model input")
				}
				if recover.Load() {
					if resumed.Add(1) == 1 && str(obj(input, "execution_progress"), "warning") == "" {
						t.Error("resuming forgot the progress warning")
					}
					if !(input["pipeline_phase"] == "assessment") {
						// Complete the unfinished step before its final
						// assessment; an answer cannot bypass an unfinished step.
						p := syntheticChatBatch()
						p["execution_step_id"] = obj(input, "execution_step")["id"]
						return p
					}
					return M{"action": "answer", "answer": "Проверка завершена без внешних действий."}
				}
				if mode == "invalid_calls" {
					return M{"action": "call", "tool_id": "unavailable.synthetic", "arguments": M{}}
				}
				if mode == "repeated_search" {
					return M{"action": "search", "query": "адресная книга"}
				}
				if mode == "repeated_tool_search" || mode == "parallel_tool_search" {
					// Changing wording must not turn rediscovery into progress.
					search := M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.files.list " + fmt.Sprint(n), "limit": 1}}
					if mode == "parallel_tool_search" {
						delete(search, "action")
						return M{"action": "parallel", "calls": []M{search, {"tool_id": "core.tools.search", "arguments": M{"query": "core.files.read_text " + fmt.Sprint(n), "limit": 1}}}}
					}
					return search
				}
				plan := "Read the synthetic object"
				if mode == "changing_plan" {
					plan += fmt.Sprint(n)
				}
				return M{"action": "call", "tool_id": "unavailable.synthetic", "arguments": M{}, "plan": []string{plan}}
			})
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Check a synthetic process"}, 202).(map[string]any))
			id := str(turn, "id")
			s.processChat(context.Background())
			// Persist some decisions, then replace the worker before the guard fires.
			for i := 0; calls.Load() < 2 && i < 12; i++ {
				pumpToolWorkflow(t, s, 1)
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 30)
			row := M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			// Plan-first execution includes the initial decision, discovery of
			// a new contract, then at most three unsuccessful reassessments.
			if row["control_state"] != "PAUSED" || row["status"] != "PROCESSING" || calls.Load() > 5 {
				t.Fatalf("no-progress execution was not bounded: state=%v status=%v calls=%d", row["control_state"], row["status"], calls.Load())
			}
			messages := workflowRecords(row["messages"])
			pause := ""
			if len(messages) > 0 {
				pause = str(messages[len(messages)-1], "content")
			}
			if !strings.Contains(pause, "приостановлено") || !strings.Contains(str(obj(row, "live"), "message"), "приостановлено") {
				t.Fatalf("pause is not visible in the ordinary dialogue and compact progress: dialogue=%q live=%q", pause, str(obj(row, "live"), "message"))
			}
			// Repeated rejected calls pause execution; their latest diagnostic
			// must survive the pause.
			if mode == "invalid_calls" && (!strings.Contains(pause, "Инструмент недоступен") || !strings.Contains(str(obj(row, "live"), "message"), "Инструмент недоступен")) {
				t.Fatal("protective pause hides the actual tool error")
			}
			before := calls.Load()
			pumpToolWorkflow(t, restarted, 10)
			if calls.Load() != before {
				t.Fatal("paused execution consumed LLM calls")
			}
			if mode == "same_plan" {
				policyJob(t, s, func(q *request) {
					if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind IN ('execution_plan_created','execution_plan_revised')`, id), "n") != 1 {
						t.Error("identical plans filled the activity history")
					}
				})
			}
			recover.Store(true)
			call(t, restarted, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Продолжи"}, 202)
			if !restarted.processChatControls(context.Background()) {
				t.Fatal("ordinary chat continuation was not interpreted")
			}
			pumpToolWorkflow(t, restarted, 12)
			row = M(call(t, s, "GET", "/api/v1/chat/requests/"+id, nil, 200).(map[string]any))
			// The resumed step needs one batch plus the final assessment.
			if row["status"] != "COMPLETED" || calls.Load() < before+1 || calls.Load() > before+2 {
				policyJob(t, s, func(q *request) {
					t.Log(q.rows(`SELECT kind,title,left(details::text,300) AS details FROM chat_activity WHERE request_id=$1 ORDER BY id DESC LIMIT 12`, id))
				})
				t.Fatal("bounded execution could not resume and finish", row["status"], before, calls.Load())
			}
		})
	}
}

func TestDynamicChatProgressWarningRecoversWithTool(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic progress"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		n := calls.Add(1)
		if n <= 2 {
			if n == 2 && (input["phase"] != "execute" || len(obj(input, "understanding")) == 0) {
				t.Error("model cannot distinguish interpretation from execution")
			}
			return M{"action": "call", "tool_id": "unavailable.synthetic", "arguments": M{}, "plan": []string{"Refresh the synthetic context"}}
		}
		if n == 3 {
			if str(obj(input, "execution_progress"), "warning") == "" {
				t.Error("repeated decision did not produce corrective feedback")
			}
			return M{"action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
		}
		if len(workflowRecords(input["observations"])) != 3 || num(obj(input, "execution_progress"), "consecutive_no_progress") != 0 {
			t.Error("successful tool did not reset no-progress counter")
		}
		return M{"action": "answer", "answer": "Контекст обновлён."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Обнови контекст"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || calls.Load() != 4 {
		t.Fatal("model did not recover through a real tool result", row["status"], calls.Load())
	}
}

func TestAcceptedDecisionResolvesEarlierRejections(t *testing.T) {
	result := M{"run_id": newID(), "tool_id": "synthetic.read", "status": "COMPLETED"}
	agent := M{"observations": []M{
		{"status": "invalid_program_response", "error": "Ответ модели не является JSON"},
		result,
		{"status": "invalid_program", "error": "undeclared tool"},
		{"status": "invalid_plan", "error": "duplicate step id"},
	}}
	chatResolveRejectedDecisions(agent)
	rows := workflowRecords(agent["observations"])
	if len(rows) != 1 || rows[0]["run_id"] != result["run_id"] || num(agent, "resolved_rejections") != 3 {
		t.Fatal("accepted decision kept stale rejections or dropped a tool result", rows)
	}
}
