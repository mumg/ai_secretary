package server

import (
	"context"
	"testing"
	"time"
)

func TestEventPolicyTransitions(t *testing.T) {
	for _, tc := range []struct {
		state               EventAnalysisState
		extraction, blocked bool
	}{
		{EventPending, false, true}, {EventProcessing, false, true},
		{EventCompleted, false, false}, {EventCompleted, true, true},
		{EventIgnored, true, false}, {EventSkipped, false, false}, {EventFailed, false, false}, {EventCancelled, false, false},
	} {
		if eventBlocksFollowing(tc.state, tc.extraction) != tc.blocked {
			t.Fatalf("unexpected transition for %s", tc.state)
		}
	}
	if eventRetryStops(7, false) || !eventRetryStops(8, false) || !eventRetryStops(1, true) || eventRetryDelay(1) != 30*time.Second || eventRetryDelay(8) != time.Hour {
		t.Fatal("retry boundary drifted")
	}
}

func TestEventSQLAndInMemoryPolicyAgree(t *testing.T) {
	s := testServer(t)
	for _, state := range []EventAnalysisState{EventPending, EventProcessing, EventCompleted, EventIgnored, EventSkipped, EventFailed, EventCancelled} {
		for _, pending := range []bool{false, true} {
			var blocked bool
			err := s.Pool.QueryRow(context.Background(), "SELECT "+eventBlockingSQL("e", true)+" FROM (SELECT $1::text AS analysis_state,jsonb_build_object('task_extraction',jsonb_build_object('status',$2::text)) AS analysis_result) e", string(state), map[bool]string{true: "PENDING", false: "COMPLETED"}[pending]).Scan(&blocked)
			if err != nil || blocked != eventBlocksFollowing(state, pending) {
				t.Fatalf("SQL state drift for %s pending=%v: %v", state, pending, err)
			}
		}
	}
}
