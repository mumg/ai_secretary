package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChatLLMPriorityAcrossProcessesAndDocumentStages(t *testing.T) {
	for _, fixed := range []bool{false, true} {
		name := "routed background"
		if fixed {
			name = "next document stage"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			started := make(chan string, 3)
			release := make(chan struct{})
			t.Cleanup(func() {
				select {
				case <-release:
				default:
					close(release)
				}
			})
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body M
				check(json.NewDecoder(r.Body).Decode(&body))
				label := "active"
				messages := body["messages"].([]any)
				prompt := str(M(messages[0].(map[string]any)), "content")
				if strings.Contains(prompt, "Synthetic chat") {
					label = "chat"
				}
				if strings.Contains(prompt, "Synthetic next stage") {
					label = "background"
				}
				started <- label
				if label == "active" {
					select {
					case <-release:
					case <-r.Context().Done():
						t.Error("running request interrupted")
						return
					}
				}
				writeJSON(w, 200, M{"message": M{"content": "Synthetic answer"}, "done": true})
			}))
			defer up.Close()
			active := routingConnection(t, s, "Synthetic active", "ollama", up.URL, "synthetic-active", "", M{})
			call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(active, "id")+"/default", nil, 200)
			// The API and worker have separate memory and share only PostgreSQL.
			worker := New(s.Pool, s.Config, s.Version)
			running := startQueuedAnalysis(worker, ctx, "message_analysis")
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			background := make(chan queuedAnalysisResult, 1)
			go func() {
				var response AnalysisResponse
				var failure error
				_, err := worker.job(ctx, func(q *request) bool {
					request := AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic next stage", Input: M{"body": "Synthetic document"}}
					if fixed {
						cfg := q.llmRoute("message_analysis")
						_, failure = q.attemptLLM(request, cfg, 0)
					} else {
						response, failure = q.analyze(request)
					}
					return false
				})
				if err != nil {
					failure = err
				}
				background <- queuedAnalysisResult{response, failure}
			}()
			if !fixed {
				waitUnboundLLM(t, s, ctx)
			} else {
				for {
					var count int
					check(s.Pool.QueryRow(ctx, "SELECT count(*) FROM llm_recent_requests WHERE phase='waiting' AND priority=0").Scan(&count))
					if count > 0 {
						break
					}
					select {
					case <-ctx.Done():
						t.Fatal(ctx.Err())
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			chat := make(chan queuedAnalysisResult, 1)
			go func() {
				var response AnalysisResponse
				var failure error
				_, err := s.job(ctx, func(q *request) bool {
					// All chat phases, including archive selection/answers, inherit priority.
					q.workflowRun = M{"object_type": "chat"}
					response, failure = q.analyze(AnalysisRequest{Purpose: "archive_answer", Prompt: "Synthetic chat", Input: M{"query": "Synthetic question"}})
					return false
				})
				if err != nil {
					failure = err
				}
				chat <- queuedAnalysisResult{response, failure}
			}()
			for {
				var count int
				check(s.Pool.QueryRow(ctx, "SELECT count(*) FROM llm_recent_requests WHERE priority=100 AND phase='waiting' AND outcome='pending'").Scan(&count))
				if count == 1 {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal("chat did not queue")
				case <-time.After(10 * time.Millisecond):
				}
			}
			close(release)
			queuedResult(t, ctx, running, "synthetic-active")
			// Keep chat waiting/running observably before background at the HTTP boundary.
			select {
			case model := <-started:
				if model != "chat" {
					t.Fatal("background stage overtook chat", model)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			queuedResult(t, ctx, chat, "synthetic-active")
			// The quiet interval is tested separately without sleeping 30 seconds.
			_, err := s.Pool.Exec(ctx, `UPDATE llm_chat_priority SET blocked_until=clock_timestamp()-interval '1 second'`)
			check(err)
			select {
			case result := <-background:
				if result.err != nil {
					t.Fatal(result.err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			var chatOrder, backgroundOrder time.Time
			check(s.Pool.QueryRow(ctx, "SELECT running_at FROM llm_recent_requests WHERE priority=100").Scan(&chatOrder))
			check(s.Pool.QueryRow(ctx, "SELECT running_at FROM llm_recent_requests WHERE priority=0 ORDER BY id DESC LIMIT 1").Scan(&backgroundOrder))
			if !chatOrder.Before(backgroundOrder) {
				t.Fatal("chat was not admitted before older background work")
			}
		})
	}
}

func TestExpiredOrCancelledChatDoesNotBlockBackgroundLLM(t *testing.T) {
	s := testServer(t)
	ctx := t.Context()
	id := s.startLLMRecent("", "archive_answer", nil, "", nil, 100)
	check(s.setLLMQueueHint(id, M{}))
	policyJob(t, s, func(q *request) {
		allowed, err := q.llmAdmissionAllowed(s.Pool, AnalysisRequest{Purpose: "message_analysis"}, M{})
		if err != nil || allowed {
			t.Fatal("live waiting chat did not block background", err)
		}
		// A background archive answer must not receive chat priority merely because
		// its purpose happens to be the same as a chat's final answer.
		if q.llmQueuePriority(AnalysisRequest{Purpose: "archive_answer"}) != 0 {
			t.Fatal("background promoted")
		}
	})
	checkRows := func() {
		policyJob(t, s, func(q *request) {
			allowed, err := q.llmAdmissionAllowed(s.Pool, AnalysisRequest{Purpose: "message_analysis"}, M{})
			if err != nil || !allowed {
				t.Fatal("stale chat blocks queue", err)
			}
		})
	}
	check(s.Pool.QueryRow(ctx, "UPDATE llm_recent_requests SET lease_until=now()-interval '1 second' WHERE id=$1 RETURNING id", id).Scan(&id))
	checkRows()
	check(s.Pool.QueryRow(ctx, "UPDATE llm_recent_requests SET lease_until=now()+interval '1 minute' WHERE id=$1 RETURNING id", id).Scan(&id))
	s.finishLLMRecent(id, llmMeasurement{}, "cancelled")
	checkRows()
}

func TestChatWorkflowPriorityAndPauseExemption(t *testing.T) {
	for _, paused := range []bool{false, true} {
		name := "normal"
		if paused {
			name = "background paused"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			graph := workflowLinear([]string{"core.trigger", "core.finish"})
			definition := "synthetic.priority"
			var background, chat string
			policyJob(t, s, func(q *request) {
				q.workflowSeed()
				q.workflowSyncDefinition(definition, "Synthetic priority", "", graph, "1", "", false, false)
				def := q.workflowDefinition(definition)
				env := M{"date": nil, "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic priority", "original": M{}, "context": M{}}
				background = str(q.workflowStart(def, graph, graph.Nodes[0].ID, env, "synthetic-background", "live", "event", newID(), "", nil), "id")
				chat = str(q.workflowStart(def, graph, graph.Nodes[0].ID, env, "synthetic-chat", "live", "chat", newID(), "", nil), "id")
			})
			if paused {
				call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
			}
			if !s.processWorkflowStep(t.Context(), "") {
				t.Fatal("chat workflow did not start")
			}
			var backgroundSteps, chatSteps int
			check(s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM wf_steps WHERE run_id=$1 AND attempts>0", background).Scan(&backgroundSteps))
			check(s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM wf_steps WHERE run_id=$1 AND attempts>0", chat).Scan(&chatSteps))
			if chatSteps != 1 || backgroundSteps != 0 {
				t.Fatal("background workflow overtook chat", chatSteps, backgroundSteps)
			}
			s.drainWorkflow(t.Context(), chat)
			var state string
			check(s.Pool.QueryRow(t.Context(), "SELECT state FROM wf_runs WHERE id=$1", chat).Scan(&state))
			if state != "COMPLETED" {
				t.Fatal("chat did not finish", state)
			}
			if paused && s.processWorkflowStep(t.Context(), background) {
				t.Fatal("background bypassed pause")
			}
		})
	}
}
