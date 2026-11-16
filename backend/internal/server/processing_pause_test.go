package server

import (
	"context"
	"testing"
	"time"
)

func TestProcessingPausePreservesQueueAndSettings(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic-pause-source", "label": "Synthetic source", "source_type": "imap", "enabled": false}, 201)
	var before string
	policyJob(t, s, func(q *request) {
		q.createEvent(M{"source_id": "synthetic-pause-source", "source_type": "imap", "external_id": "synthetic-pending", "event_type": "email", "body": "Synthetic source text", "occurred_at": time.Now(), "content_hash": "synthetic-pause"})
		before = hash(q.rows("SELECT * FROM communication_events"))
	})
	call(t, s, "PUT", "/api/v1/ui/language", M{"language": "zh"}, 200)
	for i := 0; i < 2; i++ {
		call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	}
	if s.processEvent(context.Background()) || s.processThreadTopics(context.Background()) || s.processTaskExtraction(context.Background()) || s.processContext(context.Background()) || s.processWorkflowStep(context.Background(), "") {
		t.Fatal("paused queue claimed work")
	}
	policyJob(t, s, func(q *request) {
		if hash(q.rows("SELECT * FROM communication_events")) != before {
			t.Fatal("pause changed pending events or attempts")
		}
		status := q.processingStatus()
		if num(obj(status, "metrics"), "paused") != 1 || status["status"] != "OK" || q.responseLanguage() != "zh" {
			t.Fatal("pause is not preserved or reported correctly", status)
		}
	})
	call(t, s, "POST", "/api/v1/system/processing/force", nil, 409)
	for _, body := range []M{{}, {"paused": "true"}, {"paused": nil}} {
		call(t, s, "PUT", "/api/v1/system/processing/pause", body, 422)
	}
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": false}, 200)
	policyJob(t, s, func(q *request) {
		if q.processingPaused() || hash(q.rows("SELECT * FROM communication_events")) != before {
			t.Fatal("resume changed queue contents")
		}
	})
}

func TestProcessingPauseReleasesWaitingSlotForChat(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cfg := M{"max_parallel_requests": 1}
	held := must(s.Pool.Begin(ctx))
	defer held.Rollback(context.Background())
	if err := acquireLLMConnectionSlot(ctx, held, 1, ""); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.job(ctx, func(q *request) bool {
			tx, err := q.acquireAnalysisSlot(ctx, cfg, AnalysisRequest{Purpose: "message_analysis"})
			if err != nil {
				panic(err)
			}
			_ = tx.Rollback(context.Background())
			return true
		})
		done <- err
	}()
	// Wait for the background call to queue behind the already running model.
	for {
		if llmWaiting.Load() > 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatal("background request did not wait", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
	}
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	_ = held.Rollback(context.Background())
	short, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	_, err := s.job(short, func(q *request) bool {
		tx := must(q.acquireAnalysisSlot(short, cfg, AnalysisRequest{Purpose: "chat_conversation"}))
		_ = tx.Rollback(context.Background())
		return true
	})
	if err != nil {
		t.Fatal("paused background call occupied the chat slot", err)
	}
	select {
	case err := <-done:
		t.Fatal("paused background request started", err)
	case <-time.After(100 * time.Millisecond):
	}
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": false}, 200)
	// Resuming processing does not override the chat's independent grace window.
	select {
	case <-done:
		t.Fatal("resume bypassed the chat penalty")
	case <-time.After(100 * time.Millisecond):
	}
	_, err = s.Pool.Exec(ctx, `UPDATE llm_chat_priority SET blocked_until=clock_timestamp()-interval '1 second'`)
	check(err)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("resume did not release background analysis")
	}
}

func TestPausedProcessingAdmitsArtifactWorkOwnedByChat(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/system/processing/pause", M{"paused": true}, 200)
	for _, purpose := range []AnalysisPurpose{"artifact_plan", "artifact_generate"} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		_, err := s.job(ctx, func(q *request) bool {
			q.workflowRun = M{"object_type": "chat"}
			slot, e := q.acquireAnalysisSlot(ctx, M{"max_parallel_requests": 1}, AnalysisRequest{Purpose: purpose})
			if e != nil {
				panic(e)
			}
			check(slot.Rollback(ctx))
			q.workflowRun = M{"object_type": "event"}
			allowed, e := q.llmAdmissionAllowed(s.Pool, AnalysisRequest{Purpose: purpose}, M{})
			check(e)
			if allowed || !q.processingPaused() {
				t.Fatal("background pause was bypassed or changed")
			}
			return true
		})
		cancel()
		if err != nil {
			t.Fatal("chat artifact operation was blocked by background pause", purpose, err)
		}
	}
}
