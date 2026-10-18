package server

import (
	"context"
	"testing"
	"time"
)

func TestLLMRecentLeaseSurvivesRestartAndSeparatesProcesses(t *testing.T) {
	s := testServer(t)
	worker := New(s.Pool, s.Config, s.Version)
	ctx := context.Background()
	orphan := worker.startLLMRecent("embedding_index", "", M{"title": "Synthetic index document"}, "", nil)
	worker.setLLMRecentRunning(orphan, 0)
	live := s.startLLMRecent("message_analysis", "", M{"title": "Synthetic active request"}, "", nil)
	s.setLLMRecentRunning(live, 0)
	waiting := worker.startLLMRecent("embedding_search", "", M{}, "", nil)
	if orphan == 0 || live == 0 || waiting == 0 {
		t.Fatal("request registration failed")
	}
	// Simulate loss of the worker and passage of its lease; a surviving API has
	// an old but genuinely active request, which must not hit a one-hour cutoff.
	_, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET started_at=now()-interval '5 minutes',running_at=now()-interval '5 minutes',lease_until=now()-interval '1 second' WHERE id=ANY($1)`, []int64{orphan, live, waiting})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET started_at=now()-interval '2 hours',running_at=now()-interval '2 hours' WHERE id=$1`, live); err != nil {
		t.Fatal(err)
	}
	restarted := New(s.Pool, s.Config, s.Version)
	restarted.refreshLLMRecentLease(false)
	s.refreshLLMRecentLease(false)
	read := func() map[int64]M {
		t.Helper()
		rows := map[int64]M{}
		_, e := s.job(ctx, func(q *request) bool {
			for _, row := range q.llmRecent() {
				rows[int64(num(row, "id"))] = row
			}
			return true
		})
		if e != nil {
			t.Fatal(e)
		}
		return rows
	}
	first := read()
	if first[orphan]["outcome"] != "interrupted" || first[orphan]["finished_at"] == nil {
		t.Fatal("dead worker still shown running", first[orphan])
	}
	if first[waiting]["outcome"] != "interrupted" || num(first[waiting], "duration_ms") != 0 {
		t.Fatal("dead waiter counted as execution", first[waiting])
	}
	if first[live]["outcome"] != "pending" {
		t.Fatal("live process request was interrupted", first[live])
	}
	second := read()
	if num(first[orphan], "duration_ms") != num(second[orphan], "duration_ms") {
		t.Fatal("interrupted duration keeps growing")
	}
	// A new request completes normally, independently of the interrupted one.
	resumed := restarted.startLLMRecent("embedding_index", "", M{"title": "Synthetic index document"}, "", nil)
	restarted.setLLMRecentRunning(resumed, 0)
	restarted.finishLLMRecent(resumed, llmMeasurement{started: time.Now().Add(-time.Millisecond), inputBytes: 32, outputBytes: 768}, "success")
	if _, ok := restarted.recentActive.Load(resumed); ok {
		t.Fatal("finished request retained active lease")
	}
	restarted.refreshLLMRecentLease(false)
	if row := read()[resumed]; row["outcome"] != "success" || num(row, "output_bytes") != 768 {
		t.Fatal("resumed request did not finish", row)
	}
	// Graceful shutdown expires only the caller's remaining requests.
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	s.maintainLLMRecent(stopped)
	if row := read()[live]; row["outcome"] != "interrupted" {
		t.Fatal("stopped process still shown running", row)
	}
}
