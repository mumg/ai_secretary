package server

import (
	"context"
	"testing"
)

func TestProcessingProgressIncludesTerminalErrors(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic-progress", "label": "Synthetic progress source", "source_type": "imap", "enabled": false}, 201)
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO communication_events
 (id,source_id,source_type,external_id,event_type,direction,participants,occurred_at,body,raw_headers,content_hash,analysis_state)
 SELECT gen_random_uuid(),'synthetic-progress','imap',i::text,'message','INCOMING','[]',now(),'Synthetic message','{}',md5(i::text),
 CASE WHEN i<=56 THEN 'COMPLETED' WHEN i<=59 THEN 'SKIPPED' ELSE 'FAILED' END FROM generate_series(1,61) i`)
	if err != nil {
		t.Fatal(err)
	}
	check := func(finished, pending int) {
		_, err := s.job(context.Background(), func(q *request) bool {
			metrics := obj(q.processingStatus(), "metrics")
			for key, want := range map[string]int{"events_total": 61, "events_finished": finished, "events_completed": 56, "events_excluded": 3, "events_failed": 2 - pending, "events_pending": pending} {
				if num(metrics, key) != float64(want) {
					t.Errorf("%s = %v, want %d", key, metrics[key], want)
				}
			}
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(61, 0)
	_, err = s.Pool.Exec(context.Background(), "UPDATE communication_events SET analysis_state='PENDING' WHERE source_id='synthetic-progress' AND external_id='60'")
	if err != nil {
		t.Fatal(err)
	}
	check(60, 1)
}
