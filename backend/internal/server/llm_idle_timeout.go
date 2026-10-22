package server

import (
	"context"
	"io"
	"sync"
	"time"
)

// Generation has an inactivity deadline, not a total duration limit. Parent
// cancellation still applies. The callback checks the current deadline so an
// already queued timer cannot cancel a stream that has just received data.
type llmIdleTimeout struct {
	mu       sync.Mutex
	duration time.Duration
	deadline time.Time
	timer    *time.Timer
	cancel   context.CancelCauseFunc
	stopped  bool
}

func newLLMIdleTimeout(parent context.Context, duration time.Duration) (context.Context, *llmIdleTimeout) {
	ctx, cancel := context.WithCancelCause(parent)
	idle := &llmIdleTimeout{duration: duration, deadline: time.Now().Add(duration), cancel: cancel}
	idle.timer = time.AfterFunc(duration, idle.expire)
	return ctx, idle
}

func (idle *llmIdleTimeout) expire() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	if idle.stopped {
		return
	}
	if remaining := time.Until(idle.deadline); remaining > 0 {
		idle.timer.Reset(remaining)
		return
	}
	idle.stopped = true
	idle.cancel(context.DeadlineExceeded)
}

func (idle *llmIdleTimeout) received() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	if idle.stopped {
		return
	}
	idle.deadline = time.Now().Add(idle.duration)
	idle.timer.Reset(idle.duration)
}

func (idle *llmIdleTimeout) stop() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	idle.stopped = true
	idle.timer.Stop()
	idle.cancel(context.Canceled)
}

type llmIdleBody struct {
	io.ReadCloser
	idle *llmIdleTimeout
}

func (body *llmIdleBody) Read(p []byte) (int, error) {
	n, err := body.ReadCloser.Read(p)
	if n > 0 {
		body.idle.received()
	}
	return n, err
}
