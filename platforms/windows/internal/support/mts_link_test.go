package support

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func testMTSLinkAggregates(t *testing.T, ctx context.Context, conn *pgx.Conn, revision int64) {
	t.Helper()
	if _, err := conn.Exec(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, "ROLLBACK")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const private = "SYNTHETIC_PRIVATE_CHAT synthetic-person@example.test"
	exec(`INSERT INTO communication_sources(id,label,source_type,enabled,last_error,settings) VALUES
 ('support-mts','Synthetic MTS source','plugin',true,$1,'{}'),('support-mail','Synthetic mail','imap',false,'','{}')`, private)
	exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,package_id) VALUES ('support-mts-plugin','support-mts','synthetic-unused-secret','mts_link_meetings')`)
	exec(`INSERT INTO communication_sources(id,label,source_type,enabled,settings) VALUES ('support-mts-template','Synthetic template','plugin',true,'{}')`)
	exec(`INSERT INTO plugin_installations(id,source_id,secret_encrypted,package_id,is_template) VALUES ('support-mts-package','support-mts-template','synthetic-unused-secret','mts_link_meetings',true)`)
	for _, chat := range []string{"pending", "ready", "failed", "stale", "missing", "empty"} {
		exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES ('support-mts',$1,NULL,true)`, "mts-chat:"+chat)
	}
	exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES ('support-mts','mts-chat:personal',NULL,false)`)
	addEvent := func(source, thread, state, headers string, mailing bool) {
		t.Helper()
		exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,thread_external_id,event_type,direction,subject,author,participants,occurred_at,body,raw_headers,content_hash,analysis_state,is_mailing)
 VALUES (gen_random_uuid(),$1,'plugin',gen_random_uuid()::text,$2,'message','INCOMING',$3::text,$3::text,'[]',now(),$3::text,$4::json,'synthetic',$5,$6)`, source, thread, private, headers, state, mailing)
	}
	addEvent("support-mts", "mts-chat:pending", "PENDING", "{}", false)
	addEvent("support-mts", "mts-chat:pending", "FAILED", "{}", false)
	addEvent("support-mts", "mts-chat:ready", "COMPLETED", "{}", false)
	addEvent("support-mts", "mts-chat:ready", "COMPLETED", "{}", true)
	addEvent("support-mts", "mts-chat:ready", "COMPLETED", `{"Calendar-Method":"REPLY"}`, false)
	for _, chat := range []string{"failed", "stale", "missing", "personal"} {
		addEvent("support-mts", "mts-chat:"+chat, "COMPLETED", "{}", false)
	}
	addEvent("support-mail", "mts-chat:ready", "COMPLETED", "{}", false)
	addEvent("support-mts", "unrelated-thread", "COMPLETED", "{}", false)
	for _, chat := range []string{"pending", "ready", "failed", "stale", "personal"} {
		status, summary, attempts, age := "READY", private, 0, 0
		switch chat {
		case "pending":
			status, summary = "PENDING", ""
		case "failed":
			status, summary, attempts = "FAILED", "", 3
		case "stale":
			status, summary, age = "PROCESSING", "", 31
		}
		exec(`INSERT INTO conversation_threads(id,source_id,source_type,thread_external_id,title,summary,first_event_at,last_event_at,topic_summary_status,topic_summary_attempts,topic_summary_target_version,topic_summary_target_count,updated_at)
 VALUES (gen_random_uuid(),'support-mts','plugin',$1,$2,$3,now(),now(),$4,$5,'thread-topics-v1',1,now()-$6::integer*interval '1 minute')`, "mts-chat:"+chat, private, summary, status, attempts, age)
	}
	if revision >= 94 {
		// A current READY conversation carries the snapshot of all eligible
		// messages, including pending ones, rather than the legacy algorithm tag.
		exec(`UPDATE conversation_threads t SET topic_summary_version='chat-summary-v1:synthetic',
 topic_summary_target_version=(SELECT 'chat-summary-v1:'||md5(string_agg(e.id::text,',' ORDER BY e.id)) FROM communication_events e
 WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND NOT e.is_mailing AND upper(coalesce(e.raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY'),
 topic_summary_target_count=(SELECT count(*) FROM communication_events e WHERE e.source_id=t.source_id AND e.thread_external_id=t.thread_external_id AND NOT e.is_mailing AND upper(coalesce(e.raw_headers::jsonb->>'Calendar-Method',''))<>'REPLY')`)
	}
	exec(`INSERT INTO wf_definitions(id,name,draft,enabled,published_version) VALUES ('builtin.thread_topics',$1,'{}',true,1)`, private)
	for _, run := range []struct{ chat, state, mode string }{{"stale", "RUNNING", "live"}, {"failed", "FAILED", "live"}, {"ready", "FAILED", "simulation"}} {
		exec(`INSERT INTO wf_runs(id,definition_id,version,graph,input,output,mode,root_schema,state,error,event_key,object_type,object_id,start_node)
 SELECT gen_random_uuid(),'builtin.thread_topics',1,'{}','{}','{}',$1,'public',$2,$3,gen_random_uuid()::text,'thread_topics',id::text,'start' FROM conversation_threads WHERE source_id='support-mts' AND thread_external_id=$4`, run.mode, run.state, private, "mts-chat:"+run.chat)
	}
	exec(`INSERT INTO system_settings(id,payload) VALUES (1,'{"worker":{"processing_paused":true}}') ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`)
	expected := map[string]int64{
		"sources": 1, "enabled_sources": 1, "source_errors": 1, "enabled_plugins": 1, "tracked_chats": 6,
		"chats_with_messages": 5, "messages": 8, "messages_pending": 1, "messages_processing": 0, "messages_failed": 1, "messages_completed": 6, "eligible_messages": 4,
		"threads": 4, "missing_threads": 1, "threads_without_summary": 3, "threads_with_completed_messages": 3, "threads_without_completed_messages": 1,
		"topics_ready": 1, "topics_pending": 1, "topics_processing": 1, "topics_failed": 1, "topics_exhausted": 1, "topics_stale": 1, "topics_due": 1,
		"topic_workflows_active": 1, "topic_workflows_failed": 1, "builtin_summary_enabled": 1, "paused": 1,
	}
	if revision >= 94 {
		expected["topics_due"] = 2
	}
	check := func(target int, want map[string]int64) {
		t.Helper()
		r := mtsLinkAggregate(ctx, conn, target)
		tool, _ := definition("mts_link")
		if r.Status != "warning" || !validResult(tool, r) || len(r.Metrics) != len(want) {
			t.Fatal("invalid MTS projection", r)
		}
		for key, count := range want {
			if r.Metrics[key] != count {
				t.Errorf("target %d: %s=%d, want %d", target, key, r.Metrics[key], count)
			}
		}
		raw, _ := json.Marshal(r)
		for _, secret := range []string{private, "mts-chat:", "support-mts", "support-mail", "support-mts-plugin"} {
			if strings.Contains(string(raw), secret) {
				t.Fatal("private content or identifiers escaped aggregate")
			}
		}
	}
	check(1, expected)
	for _, key := range []string{"chats_with_messages", "messages", "messages_completed", "eligible_messages", "threads", "threads_with_completed_messages", "topics_ready"} {
		expected[key]++
	}
	check(0, expected)
	exec(`UPDATE system_settings SET payload='{"worker":{"processing_paused":false}}' WHERE id=1`)
	expected["paused"] = 0
	check(0, expected)
	exec(`UPDATE wf_definitions SET enabled=false WHERE id='builtin.thread_topics'`)
	if revision < 94 {
		expected["builtin_summary_enabled"] = 0
	}
	check(0, expected)
	if revision >= 94 {
		exec(`UPDATE communication_events SET analysis_state='PENDING' WHERE source_id='support-mts' AND thread_external_id='mts-chat:ready' AND NOT is_mailing AND raw_headers::jsonb='{}'::jsonb`)
		expected["messages_pending"]++
		expected["messages_completed"]--
		expected["eligible_messages"]--
		expected["threads_with_completed_messages"]--
		expected["threads_without_completed_messages"]++
		expected["topics_due"]++
		check(0, expected)
		exec(`UPDATE communication_sources SET sync_in_progress=true WHERE id='support-mts'`)
		expected["topics_due"] = 0
		check(0, expected)
	}
}

func testMTSLinkInitialHistoryQueue(t *testing.T, ctx context.Context, conn *pgx.Conn) {
	t.Helper()
	if _, err := conn.Exec(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(ctx, "ROLLBACK")
	exec := func(sql string) {
		t.Helper()
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO communication_sources(id,label,source_type,enabled,settings,created_at)
 VALUES ('synthetic-history','Synthetic history','mts_link',true,'{}',now()-interval '1 hour')`)
	exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,thread_external_id,event_type,direction,subject,author,participants,occurred_at,body,raw_headers,content_hash,analysis_state,is_mailing)
 VALUES
 ('11111111-1111-4111-8111-111111111111','synthetic-history','mts_link','history','mts-chat:history','message','INCOMING','Synthetic history','Synthetic speaker','[]',now()-interval '2 hours','SYNTHETIC_PRIVATE_HISTORY','{}','synthetic','COMPLETED',false),
 ('22222222-2222-4222-8222-222222222222','synthetic-history','mts_link','live','mts-chat:history','message','INCOMING','Synthetic live','Synthetic speaker','[]',now(),'SYNTHETIC_PRIVATE_LIVE','{}','synthetic','PENDING',false)`)
	exec(`INSERT INTO conversation_threads(id,source_id,source_type,thread_external_id,title,summary,first_event_at,last_event_at,topic_summary_status,topic_summary_target_version,topic_summary_target_count)
 VALUES (gen_random_uuid(),'synthetic-history','mts_link','mts-chat:history','Synthetic conversation','Synthetic summary',now()-interval '2 hours',now(),'READY','chat-summary-v1:'||md5('11111111-1111-4111-8111-111111111111'),1)`)
	check := func(want int64) {
		t.Helper()
		r := mtsLinkAggregate(ctx, conn, 0)
		tool, _ := definition("mts_link")
		if r.Status != "ok" || !validResult(tool, r) || r.Metrics["topics_due"] != want {
			t.Fatalf("initial history queue: got %+v, want due=%d", r, want)
		}
		raw, _ := json.Marshal(r)
		for _, private := range []string{"SYNTHETIC_PRIVATE", "11111111", "22222222", "synthetic-history", "mts-chat:"} {
			if strings.Contains(string(raw), private) {
				t.Fatal("initial history aggregate exported private data")
			}
		}
	}
	// New live messages wait for the initial historical snapshot to finish.
	check(0)
	exec(`UPDATE communication_events SET analysis_state='PENDING' WHERE external_id='history'`)
	check(1)
	exec(`UPDATE communication_sources SET sync_in_progress=true WHERE id='synthetic-history'`)
	check(0)
	exec(`UPDATE communication_sources SET sync_in_progress=false WHERE id='synthetic-history'`)
	exec(`UPDATE communication_events SET analysis_state='COMPLETED' WHERE external_id='history'`)
	exec(`UPDATE conversation_threads SET topic_summary_version=topic_summary_target_version WHERE source_id='synthetic-history'`)
	check(1)
}

func TestMTSLinkToolRejectsArbitraryScopesAndWrites(t *testing.T) {
	h := &fakeHost{}
	e := &Engine{Host: h, Audit: &memoryAudit{}}
	for i, args := range []Arguments{{Target: -1}, {Target: 2}, {Apply: true}} {
		b, _ := json.Marshal(Command{ID: uint64(i + 1), Tool: "mts_link", Arguments: args})
		r, err := e.Execute(context.Background(), b)
		if err != nil || r.Result.Status != "invalid_request" {
			t.Fatal("unrecognized scope or write accepted", r, err)
		}
	}
}
