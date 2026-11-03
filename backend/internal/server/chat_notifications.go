package server

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// One LISTEN connection per API process fans out committed request IDs. Slow
// subscribers keep a single wake-up: their next snapshot reads the latest state.
type chatNotifications struct {
	mu          sync.Mutex
	subscribers map[string]map[chan struct{}]struct{}
	count       int
	run         *chatNotificationRun
}

type chatNotificationRun struct {
	ctx        context.Context
	cancel     context.CancelFunc
	ready      chan struct{}
	done       chan struct{}
	startupErr error // immutable after ready closes
}

func (h *chatNotifications) subscribe(s *Server, id string) (<-chan struct{}, *chatNotificationRun, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subscribers == nil {
		h.subscribers = map[string]map[chan struct{}]struct{}{}
	}
	if h.subscribers[id] == nil {
		h.subscribers[id] = map[chan struct{}]struct{}{}
	}
	wake := make(chan struct{}, 1)
	h.subscribers[id][wake] = struct{}{}
	h.count++
	if h.run == nil {
		ctx, cancel := context.WithCancel(context.Background())
		h.run = &chatNotificationRun{ctx: ctx, cancel: cancel, ready: make(chan struct{}), done: make(chan struct{})}
		go h.listen(s, h.run)
	}
	run := h.run
	return wake, run, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, exists := h.subscribers[id][wake]; !exists {
			return
		}
		delete(h.subscribers[id], wake)
		if len(h.subscribers[id]) == 0 {
			delete(h.subscribers, id)
		}
		h.count--
		if h.count == 0 && h.run != nil {
			h.run.cancel()
			h.run = nil
		}
	}
}

func (h *chatNotifications) signal(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for wake := range h.subscribers[id] {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

func (h *chatNotifications) listen(s *Server, run *chatNotificationRun) {
	defer func() {
		h.mu.Lock()
		if h.run == run {
			h.run = nil
		}
		h.mu.Unlock()
		close(run.done)
	}()
	// Copy the pool configuration, including its schema and resolved credentials.
	startup, cancelStartup := context.WithTimeout(run.ctx, 5*time.Second)
	defer cancelStartup()
	conn, err := pgx.ConnectConfig(startup, s.Pool.Config().ConnConfig.Copy())
	if conn != nil {
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = conn.Close(ctx)
		}()
	}
	var schema string
	if err == nil {
		err = conn.QueryRow(startup, "SELECT current_schema()").Scan(&schema)
	}
	if err == nil {
		_, err = conn.Exec(startup, "LISTEN improver_chat_live")
	}
	cancelStartup()
	run.startupErr = err
	close(run.ready)
	if err != nil {
		return
	}
	for run.ctx.Err() == nil {
		wait, cancel := context.WithTimeout(run.ctx, 30*time.Second)
		notification, err := conn.WaitForNotification(wait)
		cancel()
		if err != nil {
			if run.ctx.Err() != nil || conn.IsClosed() {
				return
			}
			if wait.Err() != context.DeadlineExceeded {
				return
			}
			ping, cancel := context.WithTimeout(run.ctx, 3*time.Second)
			err = conn.Ping(ping)
			cancel()
			if err != nil {
				return
			}
			continue
		}
		var change struct {
			Schema string `json:"schema"`
			ID     string `json:"request_id"`
		}
		if json.Unmarshal([]byte(notification.Payload), &change) == nil && change.Schema == schema {
			h.signal(change.ID)
		}
	}
}
