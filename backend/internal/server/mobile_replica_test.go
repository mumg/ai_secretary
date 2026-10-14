package server

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

func TestMobileApiCompatibilityAndTaskReplica(t *testing.T) {
	s := testServer(t)
	capabilities := call(t, s, "GET", "/api/v1/system/capabilities", nil, 200).(map[string]any)
	if capabilities["api_level"] != float64(2) || capabilities["min_client_api_level"] != float64(1) {
		t.Fatal("unexpected API compatibility range", capabilities)
	}
	features := capabilities["features"].(map[string]any)
	if features["mobile_replica"] != true || features["mobile_replica_delta"] != true || features["viewed_state"] != true {
		t.Fatal("missing mobile features", features)
	}

	first := call(t, s, "POST", "/api/v1/tasks", M{"title": "Подготовить тестовый документ", "priority": "HIGH"}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/tasks", M{"title": "Проверить тестовый документ", "priority": "NORMAL"}, 201).(map[string]any)
	if first["viewed_at"] != nil || second["viewed_at"] != nil {
		t.Fatal("new tasks must start unread")
	}
	page := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30&limit=1", nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 1 || page["has_more"] != true {
		t.Fatal("expected first replica page", page)
	}
	firstPageID := page["items"].([]any)[0].(map[string]any)["id"].(string)
	if firstPageID == "" || page["next_after"] != firstPageID {
		t.Fatal("invalid replica cursor", page)
	}
	secondPage := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30&limit=1&after="+firstPageID+"&snapshot="+url.QueryEscape(page["snapshot"].(string)), nil, 200).(map[string]any)
	if len(secondPage["items"].([]any)) != 1 || secondPage["has_more"] != false {
		t.Fatal("expected final replica page", secondPage)
	}
	seen := call(t, s, "PUT", "/api/v1/tasks/"+firstPageID+"/viewed", nil, 200).(map[string]any)
	if seen["viewed_at"] == nil {
		t.Fatal("task was not marked viewed", seen)
	}
	if seen["updated_at"] != first["updated_at"] && seen["updated_at"] != second["updated_at"] {
		t.Fatal("viewing must not alter task modification time", seen)
	}
	seenAgain := call(t, s, "PUT", "/api/v1/tasks/"+firstPageID+"/viewed", nil, 200).(map[string]any)
	if seenAgain["viewed_at"] != seen["viewed_at"] {
		t.Fatal("viewed timestamp must be stable")
	}
	call(t, s, "GET", "/api/v1/mobile/replica/tasks?after=invalid", nil, 422)
	for _, kind := range []string{"delegations", "meetings", "results", "threads"} {
		section := call(t, s, "GET", "/api/v1/mobile/replica/"+kind+"?days=30", nil, 200).(map[string]any)
		if section["kind"] != kind || section["has_more"] != false {
			t.Fatal("invalid empty replica section", section)
		}
	}
	delegationID := store.UUID()
	if _, err := s.Pool.Exec(context.Background(), "INSERT INTO delegations(id,title) VALUES($1,$2)", delegationID, "Подготовить тестовый отчёт"); err != nil {
		t.Fatal(err)
	}
	delegations := call(t, s, "GET", "/api/v1/mobile/replica/delegations", nil, 200).(map[string]any)
	if len(delegations["items"].([]any)) != 1 {
		t.Fatal("delegation missing from replica", delegations)
	}
	delegationDelta := call(t, s, "GET", "/api/v1/mobile/replica/delegations?since="+url.QueryEscape(delegations["snapshot"].(string)), nil, 200).(map[string]any)
	if len(delegationDelta["ids"].([]any)) != 1 || len(delegationDelta["items"].([]any)) != 0 {
		t.Fatal("unchanged delegation was sent again", delegationDelta)
	}
	acknowledged := call(t, s, "PUT", "/api/v1/delegations/"+delegationID+"/viewed", nil, 200).(map[string]any)
	if acknowledged["viewed_at"] == nil {
		t.Fatal("delegation was not marked viewed")
	}
}

func TestMobileReplicaSendsOnlyChangesAndListsCurrentIDs(t *testing.T) {
	s := testServer(t)
	first := call(t, s, "POST", "/api/v1/tasks", M{"title": "Sample report", "priority": "NORMAL"}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/tasks", M{"title": "Sample review", "priority": "NORMAL"}, 201).(map[string]any)
	initial := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30", nil, 200).(map[string]any)
	since := url.QueryEscape(initial["snapshot"].(string))
	unchanged := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30&since="+since, nil, 200).(map[string]any)
	if len(unchanged["ids"].([]any)) != 2 || len(unchanged["items"].([]any)) != 0 {
		t.Fatal("unchanged task payload was resent", unchanged)
	}
	call(t, s, "PUT", "/api/v1/tasks/"+first["id"].(string)+"/viewed", nil, 200)
	changed := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30&since="+since, nil, 200).(map[string]any)
	if len(changed["ids"].([]any)) != 2 || len(changed["items"].([]any)) != 1 ||
		changed["items"].([]any)[0].(map[string]any)["id"] != first["id"] {
		t.Fatal("viewed state was not sent as a delta", changed)
	}
	if _, err := s.Pool.Exec(context.Background(), "DELETE FROM tasks WHERE id=$1", second["id"]); err != nil {
		t.Fatal(err)
	}
	deleted := call(t, s, "GET", "/api/v1/mobile/replica/tasks?days=30&since="+since, nil, 200).(map[string]any)
	if len(deleted["ids"].([]any)) != 1 || deleted["ids"].([]any)[0] != first["id"] {
		t.Fatal("deleted task remained in the replica manifest", deleted)
	}
	call(t, s, "GET", "/api/v1/mobile/replica/tasks?since=invalid", nil, 422)
}

func TestMobileReplicaIncludesMeetingResultsAndFullThreadText(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	sourceID, eventID, meetingID, resultID, threadID := "test-mail", store.UUID(), store.UUID(), store.UUID(), store.UUID()
	now := time.Now().UTC().Truncate(time.Second)
	statements := []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO communication_sources(id,label,source_type,enabled,settings) VALUES($1,'Test mail','exchange',true,'{}')", []any{sourceID}},
		{"INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,thread_external_id,subject,author,participants,occurred_at,body,raw_headers,content_hash,analysis_state) VALUES($1,$2,'exchange','test-1','email','INCOMING','thread-1','Project note','A <a@example.test>','[]',$3,'Full offline message body','{}','test-hash','DONE')", []any{eventID, sourceID, now}},
		{"INSERT INTO conversation_threads(id,source_id,source_type,thread_external_id,title,first_event_at,last_event_at,latest_event_id) VALUES($1,$2,'exchange','thread-1','Project note',$3,$3,$4)", []any{threadID, sourceID, now, eventID}},
		{`INSERT INTO meetings(id,source_id,external_uid,source_event_id,title,starts_at,ends_at,all_day,organizer,attendees,status,method,last_event_at) VALUES($1,$2,'meeting-1',$3,'Project review',$4,$5,false,'{"name":"Alice","address":"alice@example.test"}','[]','CONFIRMED','calendar',$6)`, []any{meetingID, sourceID, eventID, now.Add(time.Hour), now.Add(2 * time.Hour), now}},
		{"INSERT INTO meeting_results(id,source_id,transcript_id,event_session_id,source_event_id,calendar_meeting_id,title,starts_at,ends_at,mts_link_keys,transcript_status,summary,decisions,agreements) VALUES($1,$2,'transcript-1','session-1',$3,$4,'Project review',$5,$6,'[]','READY','Agreed on the next step','[]','[]')", []any{resultID, sourceID, eventID, meetingID, now, now.Add(time.Hour)}},
	}
	for _, statement := range statements {
		if _, err := s.Pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, kind := range []string{"meetings", "results", "threads"} {
		section := call(t, s, "GET", "/api/v1/mobile/replica/"+kind+"?days=30", nil, 200).(map[string]any)
		if len(section["items"].([]any)) != 1 {
			t.Fatal("missing replica record", kind, section)
		}
		item := section["items"].([]any)[0].(map[string]any)
		if kind != "threads" {
			delta := call(t, s, "GET", "/api/v1/mobile/replica/"+kind+"?days=30&since="+url.QueryEscape(section["snapshot"].(string)), nil, 200).(map[string]any)
			if len(delta["ids"].([]any)) != 1 || len(delta["items"].([]any)) != 0 {
				t.Fatal("unchanged replica payload was sent again", kind, delta)
			}
		}
		if kind == "threads" {
			events := item["detail"].(map[string]any)["events"].([]any)
			if len(events) != 1 || events[0].(map[string]any)["body"] != "Full offline message body" {
				t.Fatal("thread body missing from offline snapshot", item)
			}
			if _, err := s.Pool.Exec(ctx, "UPDATE communication_events SET body='Updated offline message',updated_at=now() WHERE id=$1", eventID); err != nil {
				t.Fatal(err)
			}
			delta := call(t, s, "GET", "/api/v1/mobile/replica/threads?days=30&since="+url.QueryEscape(section["snapshot"].(string)), nil, 200).(map[string]any)
			if len(delta["ids"].([]any)) != 1 || len(delta["items"].([]any)) != 1 {
				t.Fatal("changed thread event did not refresh its replica detail", delta)
			}
		}
	}
}
