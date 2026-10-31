package server

import (
	"context"
	"testing"
	"time"
)

func schedulingMail(q *request, id, thread, subject string, at time.Time, headers M) M {
	if headers == nil {
		headers = M{}
	}
	if headers["Message-ID"] == nil {
		headers["Message-ID"] = "<" + id + ">"
	}
	return q.createEvent(M{"source_id": "synthetic-mail-order", "source_type": "imap", "external_id": id, "event_type": "email", "thread_external_id": thread, "subject": subject, "body": "Synthetic message body", "direction": "INCOMING", "participants": []M{}, "raw_headers": headers, "occurred_at": at, "content_hash": id, "analysis_state": "PENDING"})
}
func schedulingSource(t *testing.T, s *Server) {
	t.Helper()
	queueToolSource(t, s, "synthetic-mail-order")
}
func schedulingClaim(t *testing.T, q *request, id any) {
	t.Helper()
	rows := q.rows(eventClaimSQL(), false)
	if len(rows) != 1 || rows[0]["id"] != id {
		t.Fatalf("unexpected next event, want %v, got %v", id, rows)
	}
}

func TestMailQueueNewestThreadsStartAtBeginning(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	base := time.Now()
	policyJob(t, s, func(q *request) {
		ancient := schedulingMail(q, "ancient", "ancient-thread", "Synthetic archived item", base.Add(-40*24*time.Hour), nil)
		recentStart := schedulingMail(q, "recent-root", "recent-thread", "Synthetic current decision", base.Add(-30*24*time.Hour), nil)
		oldStart := schedulingMail(q, "old-root", "old-thread", "Synthetic older decision", base.Add(-3*24*time.Hour), nil)
		oldEnd := schedulingMail(q, "old-end", "old-thread", "Synthetic older decision", base.Add(-2*24*time.Hour), nil)
		recentEnd := schedulingMail(q, "recent-end", "recent-thread", "Synthetic current decision", base.Add(-time.Hour), nil)
		q.update("communication_sources", "synthetic-mail-order", M{"enabled": true, "sync_in_progress": true})
		q.prepareQueuedMail()
		if len(q.rows(eventClaimSQL(), false)) != 0 {
			t.Fatal("partial backfill became runnable")
		}
		q.update("communication_sources", "synthetic-mail-order", M{"sync_in_progress": false})
		q.prepareQueuedMail()
		for _, row := range []M{recentStart, recentEnd, oldStart, oldEnd, ancient} {
			schedulingClaim(t, q, row["id"])
			q.update("communication_events", row["id"], M{"analysis_state": "COMPLETED"})
		}
		if num(q.one("SELECT count(*) AS n FROM llm_recent_requests"), "n") != 0 || num(q.wfOne("SELECT count(*) AS n FROM wf_runs"), "n") != 0 {
			t.Fatal("thread preparation called a model or started work")
		}
	})
}

func TestMailQueueNativeRepliesAndAmbiguousTitles(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	base := time.Now()
	policyJob(t, s, func(q *request) {
		root := schedulingMail(q, "root", "<root>", "Synthetic original title", base.Add(-3*time.Hour), nil)
		middle := schedulingMail(q, "middle", "<root>", "Re: Synthetic original title", base.Add(-2*time.Hour), M{"In-Reply-To": "<root>"})
		tail := schedulingMail(q, "tail", "<middle>", "Synthetic changed title", base.Add(-time.Hour), M{"In-Reply-To": "<middle>"})
		nativeA := schedulingMail(q, "native-a", "native-conversation-a", "Synthetic shared title", base.Add(-time.Hour), nil)
		nativeB := schedulingMail(q, "native-b", "native-conversation-b", "Synthetic shared title", base.Add(-time.Hour), nil)
		weak := schedulingMail(q, "weak", "weak", "Synthetic shared title", base.Add(-time.Hour), nil)
		q.prepareSourceMailQueue("synthetic-mail-order")
		for _, event := range []M{root, middle, tail} {
			row := q.get("communication_events", event["id"])
			if str(row, "thread_external_id") != "<root>" {
				t.Fatal("reply links were not resolved transitively", row)
			}
			if q.reconcileThread(row)["thread_external_id"] != "<root>" {
				t.Fatal("subject matching broke a native chain")
			}
		}
		a, b, w := q.get("communication_events", nativeA["id"]), q.get("communication_events", nativeB["id"]), q.get("communication_events", weak["id"])
		if a["thread_external_id"] == b["thread_external_id"] || w["thread_external_id"] == a["thread_external_id"] || w["thread_external_id"] == b["thread_external_id"] {
			t.Fatal("ambiguous title merged native conversations")
		}
		if q.reconcileThread(w)["thread_external_id"] != w["thread_external_id"] {
			t.Fatal("weak title absorbed a different native conversation")
		}
		if str(obj(q.get("communication_events", tail["id"]), "raw_headers"), "In-Reply-To") != "<middle>" {
			t.Fatal("original headers changed")
		}
	})
}

func TestMailQueueAppendedReplyKeepsUnfinishedPrefixFirst(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	base := time.Now()
	policyJob(t, s, func(q *request) {
		root := schedulingMail(q, "prefix", "<prefix>", "Synthetic prefix", base.Add(-30*24*time.Hour), nil)
		other := schedulingMail(q, "other", "other-thread", "Synthetic unrelated item", base.Add(-5*24*time.Hour), nil)
		q.prepareQueuedMail()
		schedulingClaim(t, q, other["id"])
		reply := schedulingMail(q, "reply", "<prefix>", "Re: Synthetic prefix", base, M{"References": "<prefix>", "In-Reply-To": "<prefix>"})
		q.prepareQueuedMail()
		schedulingClaim(t, q, root["id"])
		q.update("communication_events", root["id"], M{"analysis_state": "COMPLETED", "semantic_summary": "Saved prefix context", "analysis_result": M{"task_extraction": M{"status": "PENDING"}}})
		schedulingClaim(t, q, other["id"])
		q.update("communication_events", root["id"], M{"analysis_result": M{"task_extraction": M{"status": "COMPLETED"}}})
		schedulingClaim(t, q, reply["id"])
		if q.get("communication_events", root["id"])["semantic_summary"] != "Saved prefix context" {
			t.Fatal("completed prefix was reset")
		}
	})
}

func TestMailQueueActiveChainDoesNotBlockOtherThreads(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	var first, reply, other any
	base := time.Now()
	policyJob(t, s, func(q *request) {
		first = schedulingMail(q, "active-first", "active-thread", "Synthetic active chain", base.Add(-3*time.Hour), nil)["id"]
		reply = schedulingMail(q, "active-reply", "active-thread", "Synthetic active chain", base, nil)["id"]
		other = schedulingMail(q, "independent", "independent-thread", "Synthetic independent chain", base.Add(-time.Hour), nil)["id"]
		q.prepareQueuedMail()
		schedulingClaim(t, q, first)
		q.update("communication_events", first, M{"analysis_state": "PROCESSING"})
	})
	locked, err := s.Pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer locked.Rollback(context.Background())
	if _, err = locked.Exec(context.Background(), "SELECT id FROM communication_events WHERE id=$1 FOR NO KEY UPDATE", first); err != nil {
		t.Fatal(err)
	}
	policyJob(t, s, func(q *request) { schedulingClaim(t, q, other) })
	if err = locked.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}
	policyJob(t, s, func(q *request) {
		q.update("communication_events", first, M{"analysis_state": "COMPLETED"})
		schedulingClaim(t, q, reply)
	})
}

func TestInitialMailBackfillFailureKeepsAnalysisBlocked(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	s.Config.DatabaseURL = s.Pool.Config().ConnConfig.ConnString()
	attempts := 0
	var rootID any
	saved := builtInSourceAdapters["imap"]
	t.Cleanup(func() { builtInSourceAdapters["imap"] = saved })
	builtInSourceAdapters["imap"] = sourceSyncAdapter{BlockAnalysis: true, Sync: func(q *request, source M, _ bool) int {
		attempts++
		if attempts == 1 {
			schedulingMail(q, "downloaded-reply", "<downloaded-root>", "Re: Synthetic import", time.Now().Add(-time.Hour), M{"References": "<downloaded-root>"})
			q.checkpointSource(str(source, "id"))
			fail(502, "Synthetic interrupted download")
		}
		rootID = schedulingMail(q, "downloaded-root", "<downloaded-root>", "Synthetic import", time.Now().Add(-48*time.Hour), nil)["id"]
		schedulingMail(q, "unrelated-old", "unrelated-old", "Synthetic old import", time.Now().Add(-72*time.Hour), nil)
		return 2
	}}
	policyJob(t, s, func(q *request) {
		q.update("communication_sources", "synthetic-mail-order", M{"enabled": true, "settings": M{"poll_interval_seconds": 1}})
	})
	s.syncSources(t.Context())
	policyJob(t, s, func(q *request) {
		source := q.get("communication_sources", "synthetic-mail-order")
		if !boolean(source, "sync_in_progress") || source["last_sync_at"] != nil {
			t.Fatal("partial initial history was unblocked", source["sync_in_progress"])
		}
		if len(q.rows(eventClaimSQL(), false)) != 0 {
			t.Fatal("incomplete history became runnable")
		}
		q.exec("UPDATE component_statuses SET observed_at=now()-interval '1 hour' WHERE id='source-synthetic-mail-order'")
	})
	if s.processEvent(t.Context()) {
		t.Fatal("partial history was analyzed after a failed download")
	}
	s.syncSources(t.Context())
	policyJob(t, s, func(q *request) {
		source := q.get("communication_sources", "synthetic-mail-order")
		if boolean(source, "sync_in_progress") || source["last_sync_at"] == nil {
			t.Fatal("successful backfill did not release processing")
		}
		schedulingClaim(t, q, rootID)
	})
}

func TestMailTopicSummaryWaitsForWholeConversation(t *testing.T) {
	s := testServer(t)
	schedulingSource(t, s)
	policyJob(t, s, func(q *request) {
		first := schedulingMail(q, "summary-first", "summary-chain", "Synthetic full summary", time.Now().Add(-time.Hour), nil)
		last := schedulingMail(q, "summary-last", "summary-chain", "Synthetic full summary", time.Now(), nil)
		q.prepareQueuedMail()
		q.update("communication_events", first["id"], M{"analysis_state": "COMPLETED"})
		if len(q.rows(threadTopicsClaimSQL)) != 0 {
			t.Fatal("summary started on a partial email chain")
		}
		q.update("communication_events", last["id"], M{"analysis_state": "COMPLETED"})
		if len(q.rows(threadTopicsClaimSQL)) != 1 {
			t.Fatal("complete chain summary did not become runnable")
		}
	})
}

func TestMailQueueReplyOrderOverridesEqualOrSkewedTimestamps(t *testing.T) {
	for _, skew := range []time.Duration{0, 10 * time.Minute} {
		t.Run(skew.String(), func(t *testing.T) {
			s := testServer(t)
			schedulingSource(t, s)
			base := time.Now()
			policyJob(t, s, func(q *request) {
				root := schedulingMail(q, "clock-root", "<clock-root>", "Synthetic clock ordering", base.Add(skew), nil)
				reply := schedulingMail(q, "clock-reply", "<clock-root>", "Re: Synthetic clock ordering", base, M{"In-Reply-To": "<clock-root>"})
				q.prepareQueuedMail()
				schedulingClaim(t, q, root["id"])
				root = q.update("communication_events", root["id"], M{"analysis_state": "COMPLETED", "semantic_summary": "Verified synthetic prefix"})
				reply = q.get("communication_events", reply["id"])
				schedulingClaim(t, q, reply["id"])
				input := q.messageAnalysisContext(reply)
				if len(input.Previous) != 1 || input.Previous[0]["id"] != root["id"] {
					t.Fatal("logical predecessor missing from model context", input.Previous)
				}
			})
		})
	}
}
