package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChatConfirmationReturnsExplicitDecisionAcrossRestart(t *testing.T) {
	for _, tc := range []struct{ mode, status string }{{"", "APPROVED"}, {"confirmation", "APPROVED"}, {"confirmation", "REJECTED"}} {
		t.Run(tc.mode+tc.status, func(t *testing.T) {
			s := testServer(t)
			var calls atomic.Int64
			chatWorkflowModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				calls.Add(1)
				observations := workflowRecords(input["observations"])
				if len(observations) == 0 {
					args := M{"title": "Synthetic confirmation", "proposal": []M{{"label": "Действие", "value": "Подтвердить учебный вариант"}}}
					if tc.mode != "" {
						args["answer_mode"] = tc.mode
					}
					return M{"action": "call", "tool_id": "core.review", "arguments": args}
				}
				if obj(observations[0], "result")["status"] != "APPROVED" {
					t.Error("confirmation was lost or inferred from an empty result", observations)
				}
				if num(obj(input, "execution_progress"), "consecutive_no_progress") != 0 || str(obj(input, "execution_progress"), "warning") != "" {
					t.Error("restored confirmation retained stale completion failures")
				}
				return M{"action": "answer", "answer": "Подтверждение получено."}
			})
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Запроси синтетическое подтверждение"}, 202).(map[string]any))
			s.processChat(context.Background())
			pumpToolWorkflow(t, s, 10)
			var review M
			policyJob(t, s, func(q *request) { review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`) })
			body := M{"status": tc.status, "revision": review["revision"]}
			path := "/api/v1/review/" + str(review, "id") + "/decision"
			call(t, s, "POST", path, body, 200)
			call(t, s, "POST", path, body, 200)
			if tc.mode == "" {
				// Reproduce an older worker that already consumed the approval
				// as null and retained failed completion checks across a restart.
				s.drainWorkflow(context.Background(), str(review, "run_id"))
				policyJob(t, s, func(q *request) {
					parent := q.wfOne(`SELECT s.* FROM wf_steps s WHERE s.run_id=(SELECT parent_id FROM wf_runs WHERE id=$1) AND s.input->'context' ? 'tool_agent'`, review["run_id"])
					env := obj(parent, "input")
					agent := obj(obj(env, "context"), "tool_agent")
					agent["children"] = []M{}
					agent["observations"] = []M{{"run_id": review["run_id"], "tool_id": "core.review", "status": "COMPLETED", "result": nil}, {"status": "invalid_completion", "error": "Synthetic missing approval"}}
					agent["stalled_turns"], agent["last_problem"], agent["progress_warning"] = 2, "Synthetic missing approval", "Synthetic old warning"
					q.wfExec(`UPDATE wf_steps SET input=$2 WHERE id=$1`, parent["id"], workflowJSON(env))
				})
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 15)
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" || row["control_state"] == "PAUSED" {
				t.Fatal("confirmation led to a stalled chat", row["status"], row["error"])
			}
			if tc.status == "REJECTED" && (calls.Load() != 1 || !strings.Contains(str(row, "answer"), "отменено")) {
				t.Fatal("rejected confirmation continued the agent", calls.Load(), row["answer"])
			}
			policyJob(t, restarted, func(q *request) {
				observations := []M{{"run_id": review["run_id"], "tool_id": "core.review", "status": "COMPLETED", "result": nil}}
				if !q.chatRestoreReviewResults(observations) || obj(observations[0], "result")["status"] != tc.status {
					t.Error("older persisted confirmation could not be restored", observations)
				}
				if q.chatRestoreReviewResults(observations) {
					t.Error("restoration repeatedly resets the progress guard")
				}
				if q.chatReviewResult(newID(), nil) != nil {
					t.Error("approval invented without a saved decision")
				}
			})
		})
	}
}
