package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQueueStatusRateAndWebSocketSnapshots(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
	states := []string{"COMPLETED", "COMPLETED", "COMPLETED", "IGNORED", "PENDING", "PROCESSING", "FAILED"}
	var pendingID any
	_, err := s.job(context.Background(), func(q *request) bool {
		for i, state := range states {
			event := threadTestMail(t, state+time.Duration(i).String(), "").Event
			event["source_id"] = "mail"
			event["source_type"] = "imap"
			event["direction"] = "INCOMING"
			event["content_hash"] = time.Duration(i).String()
			event["analysis_state"] = state
			age := 5 * time.Minute
			if i == 2 {
				age = 20 * time.Minute
			}
			if state == "COMPLETED" || state == "IGNORED" {
				event["analyzed_at"] = time.Now().Add(-age)
			}
			row := q.createEvent(event)
			if state == "PENDING" {
				pendingID = row["id"]
			}
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	s.live.ready = true
	server := httptest.NewServer(s)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	connect := func() *websocket.Conn {
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/api/v1/realtime?status=1", nil)
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	read := func(conn *websocket.Conn) M {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var frame M
			if err := json.Unmarshal(data, &frame); err != nil {
				t.Fatal(err)
			}
			if frame["type"] == "ping" {
				if err := conn.Write(ctx, websocket.MessageText, []byte("pong")); err != nil {
					t.Fatal(err)
				}
			}
			if frame["type"] == "status" {
				for _, v := range obj(frame, "data")["components"].([]any) {
					row := M(v.(map[string]any))
					if row["id"] == "processing" {
						return obj(row, "metrics")
					}
				}
				t.Fatal("processing component missing")
			}
		}
	}
	conn := connect()
	defer conn.CloseNow()
	metrics := read(conn)
	if num(metrics, "events_total") != 7 || num(metrics, "events_completed") != 3 || num(metrics, "events_excluded") != 1 || num(metrics, "events_processing") != 1 || num(metrics, "events_completed_last_15m") != 2 || math.Abs(num(metrics, "events_rate_per_minute")-2.0/15) > 1e-9 {
		t.Fatal(metrics)
	}
	_, err = s.Pool.Exec(ctx, "UPDATE communication_events SET analysis_state='COMPLETED',analyzed_at=now() WHERE id=$1", pendingID)
	if err != nil {
		t.Fatal(err)
	}
	s.publish("events")
	for num(metrics, "events_completed") != 4 {
		metrics = read(conn)
	}
	if num(metrics, "events_pending") != 0 || num(metrics, "events_completed_last_15m") != 3 {
		t.Fatal(metrics)
	}
	conn.CloseNow()
	reconnected := connect()
	defer reconnected.CloseNow()
	if num(read(reconnected), "events_completed") != 4 {
		t.Fatal("reconnect did not receive current snapshot")
	}
}

func TestStatusSnapshotServesRecentCacheDuringSlowRefresh(t *testing.T) {
	s := &Server{}
	cached := M{"overall_status": "OK", "components": []M{}}
	s.live.statusSnapshot = cached
	s.live.statusAt = time.Now().Add(-3 * time.Second)
	s.live.statusRefreshing = true
	s.live.statusRefreshDone = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := s.statusSnapshot(ctx)
	if err != nil || got["overall_status"] != cached["overall_status"] {
		t.Fatalf("recent cached status should not wait for a slow refresh: %v, %v", got, err)
	}
	s.live.statusAt = time.Now().Add(-31 * time.Second)
	if _, err := s.statusSnapshot(ctx); err != context.Canceled {
		t.Fatalf("expired status should wait for refresh or cancellation, got %v", err)
	}
}

// A transient status-snapshot failure (pool starvation, slow database) must
// not close the realtime socket: the client shows it as a lost connection
// even though the server and the database stay available.
func TestRealtimeSurvivesStatusSnapshotOutage(t *testing.T) {
	s := testServer(t)
	s.live.ready = true
	server := httptest.NewServer(s)
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/api/v1/realtime?status=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	frames := make(chan M, 16)
	socketError := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				socketError <- err
				return
			}
			var frame M
			if err := json.Unmarshal(data, &frame); err != nil {
				continue
			}
			if frame["type"] == "ping" {
				if err := conn.Write(ctx, websocket.MessageText, []byte("pong")); err != nil {
					socketError <- err
					return
				}
				continue
			}
			if frame["type"] == "status" {
				frames <- frame
			}
		}
	}()
	waitForStatus := func(label string) {
		select {
		case <-frames:
		case err := <-socketError:
			t.Fatalf("realtime socket closed while waiting for %s snapshot: %v", label, err)
		case <-time.After(20 * time.Second):
			t.Fatalf("no %s status snapshot arrived", label)
		}
	}
	waitForStatus("initial")
	held := []*pgxpool.Conn{}
	defer func() {
		for _, c := range held {
			c.Release()
		}
	}()
	for {
		c, err := s.Pool.Acquire(ctx)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
		if s.Pool.Stat().IdleConns() == 0 && len(held) >= int(s.Pool.Stat().MaxConns()) {
			break
		}
	}
	s.live.statusMu.Lock()
	s.live.statusAt = time.Now().Add(-time.Minute)
	s.live.statusMu.Unlock()
	release := time.After(22 * time.Second)
	outageEnd := time.Now().Add(22 * time.Second)
	for time.Now().Before(outageEnd) {
		select {
		case err := <-socketError:
			t.Fatalf("realtime socket closed during a transient snapshot outage (%d connections held): %v", len(held), err)
		case <-release:
			for _, c := range held {
				c.Release()
			}
			held = nil
		case <-time.After(100 * time.Millisecond):
		}
	}
	for _, c := range held {
		c.Release()
	}
	held = nil
	waitForStatus("recovered")
}
