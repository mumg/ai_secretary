package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type chatSnapshotQueries struct {
	count         atomic.Int64
	workflowCount atomic.Int64
	listenerPID   atomic.Uint32
}

func (c *chatSnapshotQueries) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "FROM chat_requests r LEFT JOIN chat_request_live") {
		c.count.Add(1)
	}
	if strings.Contains(data.SQL, "FOR UPDATE OF s SKIP LOCKED LIMIT 1") {
		c.workflowCount.Add(1)
	}
	if data.SQL == "LISTEN improver_chat_live" {
		c.listenerPID.Store(conn.PgConn().PID())
	}
	return ctx
}
func (*chatSnapshotQueries) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestChatLiveWaitsForCommittedChangesWithoutPolling(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic notification question"}, 202).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Unrelated synthetic question"}, 202).(map[string]any))
	queries := &chatSnapshotQueries{}
	config := s.Pool.Config()
	config.ConnConfig.Tracer = queries
	pool := must(pgxpool.NewWithConfig(t.Context(), config))
	t.Cleanup(pool.Close)
	api := httptest.NewServer(New(pool, s.Config, s.Version))
	t.Cleanup(api.Close)
	open := func() <-chan M {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		request := must(http.NewRequestWithContext(ctx, "GET", api.URL+"/api/v1/chat/requests/"+str(row, "id")+"/live", nil))
		response := must(http.DefaultClient.Do(request))
		t.Cleanup(func() { response.Body.Close() })
		if response.StatusCode != 200 {
			t.Fatalf("stream status: %d", response.StatusCode)
		}
		updates := make(chan M, 16)
		go func() {
			defer close(updates)
			scanner := bufio.NewScanner(response.Body)
			for scanner.Scan() {
				if !strings.HasPrefix(scanner.Text(), "data: ") {
					continue
				}
				var update M
				if json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update) == nil {
					select {
					case updates <- update:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
		return updates
	}
	read := func(updates <-chan M) M {
		t.Helper()
		select {
		case update, ok := <-updates:
			if !ok {
				t.Fatal("stream closed before the update")
			}
			return update
		case <-time.After(2 * time.Second):
			t.Fatal("committed change was not delivered")
			return nil
		}
	}
	first, second := open(), open()
	read(first)
	read(second)
	baseline := queries.count.Load()
	time.Sleep(600 * time.Millisecond)
	if got := queries.count.Load() - baseline; got != 0 {
		t.Fatalf("idle chat streams still poll PostgreSQL: %d snapshot queries in 600ms", got)
	}
	checkExec := func(sql string, args ...any) { _, err := s.Pool.Exec(t.Context(), sql, args...); check(err) }
	checkExec(`UPDATE chat_request_live SET revision=revision+1,partial_answer='Unrelated draft' WHERE request_id=$1`, other["id"])
	time.Sleep(100 * time.Millisecond)
	if queries.count.Load() != baseline {
		t.Fatal("another request woke the chat streams")
	}
	monitor := must(pgx.ConnectConfig(t.Context(), s.Pool.Config().ConnConfig.Copy()))
	t.Cleanup(func() { monitor.Close(context.Background()) })
	_, err := monitor.Exec(t.Context(), "LISTEN improver_chat_live")
	check(err)
	tx := must(s.Pool.Begin(t.Context()))
	t.Cleanup(func() { tx.Rollback(context.Background()) })
	_, err = tx.Exec(t.Context(), `UPDATE chat_request_live SET revision=revision+1,partial_answer='Synthetic partial answer' WHERE request_id=$1`, row["id"])
	check(err)
	select {
	case <-first:
		t.Fatal("uncommitted answer leaked into the stream")
	case <-time.After(100 * time.Millisecond):
	}
	committed := time.Now()
	check(tx.Commit(t.Context()))
	notifyCtx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	notification := must(monitor.WaitForNotification(notifyCtx))
	var signal M
	check(json.Unmarshal([]byte(notification.Payload), &signal))
	if signal["request_id"] != row["id"] || len(signal) != 2 || strings.Contains(notification.Payload, "Synthetic") {
		t.Fatal("NOTIFY must contain only the request and schema identifiers", signal)
	}
	for _, updates := range []<-chan M{first, second} {
		if update := read(updates); update["partial_answer"] != "Synthetic partial answer" {
			t.Fatal("committed partial answer missing", update["stage"])
		}
	}
	t.Logf("COMMIT to both SSE clients: %s", time.Since(committed))
	rolledBack := must(s.Pool.Begin(t.Context()))
	_, err = rolledBack.Exec(t.Context(), `UPDATE chat_request_live SET revision=revision+1,partial_answer='Rolled back draft' WHERE request_id=$1`, row["id"])
	check(err)
	check(rolledBack.Rollback(t.Context()))
	select {
	case <-first:
		t.Fatal("ROLLBACK delivered a draft")
	case <-time.After(100 * time.Millisecond):
	}
	checkExec("SELECT pg_notify('improver_chat_live',$1)", string(workflowJSON(M{"schema": "another_namespace", "request_id": row["id"]})))
	baseline = queries.count.Load()
	time.Sleep(100 * time.Millisecond)
	if queries.count.Load() != baseline {
		t.Fatal("a different schema woke the chat stream")
	}
	pid := queries.listenerPID.Load()
	if pid == 0 {
		t.Fatal("chat subscription did not open a LISTEN connection")
	}
	checkExec("SELECT pg_terminate_backend($1)", int64(pid))
	for _, updates := range []<-chan M{first, second} {
		select {
		case _, open := <-updates:
			if open {
				t.Fatal("broken subscription delivered a stale snapshot")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("broken LISTEN left an apparently healthy stale stream")
		}
	}
	checkExec(`UPDATE chat_requests SET status='COMPLETED',answer='Synthetic final answer',completed_at=now() WHERE id=$1`, row["id"])
	first, second = open(), open()
	for _, updates := range []<-chan M{first, second} {
		if update := read(updates); update["answer"] != "Synthetic final answer" || update["status"] != "COMPLETED" {
			t.Fatal("final answer missing after COMMIT", update["status"])
		}
	}
}

func TestWorkflowNotificationDeliversSavedChatWithoutIdlePolling(t *testing.T) {
	for _, wait := range []time.Duration{0, 400 * time.Millisecond} {
		t.Run(wait.String(), func(t *testing.T) {
			s := testServer(t)
			row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic ready answer"}, 202).(map[string]any))
			queries := &chatSnapshotQueries{}
			cfg := s.Pool.Config()
			cfg.ConnConfig.Tracer = queries
			pool := must(pgxpool.NewWithConfig(t.Context(), cfg))
			t.Cleanup(pool.Close)
			executor := New(pool, s.Config, s.Version)
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			listening := executor.processingWake.snapshot()
			listenerDone := make(chan struct{})
			go func() { defer close(listenerDone); executor.listenProcessingWake(ctx) }()
			t.Cleanup(func() { cancel(); <-listenerDone })
			select {
			case <-listening:
			case <-time.After(2 * time.Second):
				t.Fatal("worker did not subscribe to PostgreSQL")
			}
			go func() { defer close(done); executor.workflowExecutor(ctx) }()
			t.Cleanup(func() { cancel(); <-done })
			deadline := time.Now().Add(2 * time.Second)
			for queries.workflowCount.Load() < 4 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if queries.workflowCount.Load() < 4 {
				t.Fatal("workflow executors did not start")
			}
			time.Sleep(50 * time.Millisecond)
			baseline := queries.workflowCount.Load()
			time.Sleep(1100 * time.Millisecond)
			if queries.workflowCount.Load() != baseline {
				t.Fatal("idle workflow executors still poll for ready steps")
			}
			graph := workflowLinear([]string{"core.trigger", "core.set", "builtin.chat.save", "core.finish"})
			graph.Nodes[1].Parameters = M{"values": M{"context.chat_answer": M{"answer": "Synthetic saved answer", "references": []M{}}}}
			ready := time.Now()
			policyJob(t, s, func(q *request) {
				q.workflowSeed()
				definition := q.wfOne("SELECT * FROM wf_definitions WHERE id='builtin.chat'")
				original := q.get("chat_requests", row["id"])
				env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic result", "original": original, "context": M{}}
				run := q.workflowStart(definition, graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(row, "id"), "", nil)
				if wait > 0 {
					q.wfExec(`UPDATE wf_steps SET state='WAITING_TIME',next_at=$2 WHERE run_id=$1 AND node_id=$3`, run["id"], time.Now().Add(wait), graph.Nodes[0].ID)
				}
			})
			api := httptest.NewServer(New(s.Pool, s.Config, s.Version))
			t.Cleanup(api.Close)
			request := must(http.NewRequestWithContext(ctx, "GET", api.URL+"/api/v1/chat/requests/"+str(row, "id")+"/live", nil))
			response := must(http.DefaultClient.Do(request))
			t.Cleanup(func() { response.Body.Close() })
			scanner := bufio.NewScanner(response.Body)
			for scanner.Scan() {
				if !strings.HasPrefix(scanner.Text(), "data: ") {
					continue
				}
				var update M
				check(json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update))
				if update["status"] == "COMPLETED" {
					if update["answer"] != "Synthetic saved answer" {
						t.Fatal("saved answer changed")
					}
					elapsed := time.Since(ready)
					t.Logf("ready workflow to final SSE: %s (scheduled wait %s)", elapsed, wait)
					if elapsed < wait {
						t.Fatal("scheduled work ran before its deadline")
					}
					if elapsed > 750*time.Millisecond+wait {
						t.Fatalf("ready answer waited for a polling interval: %s", elapsed)
					}
					return
				}
			}
			t.Fatal("workflow did not deliver a final SSE", scanner.Err())
		})
	}
}

func TestChatReadyAgentContinuationDoesNotWaitTwoSeconds(t *testing.T) {
	s := testServer(t)
	// TODO(program mode): rewrite with a plan and program; the legacy search
	// is rejected synchronously, which still exercises the immediate wake.
	chatWorkflowRejectLegacy(s)
	var firstDecision atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			firstDecision.CompareAndSwap(0, time.Now().UnixNano())
			return M{"action": "search", "query": "core.tools.search"}
		}
		return M{"action": "answer", "answer": "Synthetic agent answer"}
	})
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic request requiring only catalog reading"}, 202).(map[string]any))
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	listening := s.processingWake.snapshot()
	listenerDone := make(chan struct{})
	go func() { defer close(listenerDone); s.listenProcessingWake(ctx) }()
	t.Cleanup(func() { cancel(); <-listenerDone })
	select {
	case <-listening:
	case <-ctx.Done():
		t.Fatal("worker listener did not start")
	}
	if !s.processChat(ctx) {
		t.Fatal("chat request was not claimed")
	}
	// Catalog search is synchronous: it leaves no child to wait for. Check
	// the persisted scheduling decision, rather than treating CPU/SQL time
	// under -race and a concurrent build as evidence of an artificial timer.
	var waiting int
	check(s.Pool.QueryRow(ctx, `SELECT count(*) FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE r.object_type='chat' AND r.object_id=$1 AND s.state='WAITING_CHILDREN'`, str(row, "id")).Scan(&waiting))
	if firstDecision.Load() == 0 || waiting != 0 {
		t.Fatal("ready catalog continuation was not executed immediately")
	}
	done := make(chan struct{})
	go func() { defer close(done); s.workflowExecutor(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	api := httptest.NewServer(s)
	t.Cleanup(api.Close)
	request := must(http.NewRequestWithContext(ctx, "GET", api.URL+"/api/v1/chat/requests/"+str(row, "id")+"/live", nil))
	response := must(http.DefaultClient.Do(request))
	t.Cleanup(func() { response.Body.Close() })
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		if !strings.HasPrefix(scanner.Text(), "data: ") {
			continue
		}
		var update M
		check(json.Unmarshal([]byte(strings.TrimPrefix(scanner.Text(), "data: ")), &update))
		if update["status"] == "COMPLETED" {
			elapsed := time.Since(time.Unix(0, firstDecision.Load()))
			t.Logf("ready agent decision to final SSE: %s", elapsed)
			if update["answer"] != "Synthetic agent answer" {
				t.Fatal("ready agent continuation did not deliver its result")
			}
			return
		}
	}
	t.Fatal("chat did not deliver its final answer", scanner.Err())
}
