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
// Some platforms pause Go's monotonic clock during system sleep. A bounded
// watchdog also checks wall time, so waking cannot retain a dead socket's slot
// for another full interval. The monotonic deadline still bounds clock rollback.
type llmIdleTimeout struct {
	mu           sync.Mutex
	duration     time.Duration
	deadline     time.Time
	wallDeadline time.Time
	timer        *time.Timer
	cancel       context.CancelCauseFunc
	stopped      bool
}

func newLLMIdleTimeout(parent context.Context, duration time.Duration) (context.Context, *llmIdleTimeout) {
	ctx, cancel := context.WithCancelCause(parent)
	now := time.Now()
	idle := &llmIdleTimeout{duration: duration, deadline: now.Add(duration), wallDeadline: now.Round(0).Add(duration), cancel: cancel}
	// AfterFunc starts its goroutine before timer is assigned. Publish the
	// pointer under the same lock used by the watchdog (including Reset).
	idle.mu.Lock()
	idle.timer = time.AfterFunc(min(duration, time.Second), idle.expire)
	idle.mu.Unlock()
	return ctx, idle
}

func (idle *llmIdleTimeout) expire() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	if idle.stopped {
		return
	}
	if remaining := idle.remaining(time.Now()); remaining > 0 {
		idle.timer.Reset(min(remaining, time.Second))
		return
	}
	idle.stopped = true
	idle.cancel(context.DeadlineExceeded)
}

func (idle *llmIdleTimeout) remaining(now time.Time) time.Duration {
	return min(idle.deadline.Sub(now), idle.wallDeadline.Sub(now.Round(0)))
}

func (idle *llmIdleTimeout) received() {
	idle.mu.Lock()
	defer idle.mu.Unlock()
	if idle.stopped {
		return
	}
	now := time.Now()
	// Buffered headers or bytes can arrive on wake before the watchdog runs.
	// They must not revive a connection whose inactivity interval has expired.
	if idle.remaining(now) <= 0 {
		idle.stopped = true
		idle.timer.Stop()
		idle.cancel(context.DeadlineExceeded)
		return
	}
	idle.deadline = now.Add(idle.duration)
	idle.wallDeadline = now.Round(0).Add(idle.duration)
	idle.timer.Reset(min(idle.duration, time.Second))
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
	idle     *llmIdleTimeout
	progress func()
}

func (body *llmIdleBody) Read(p []byte) (int, error) {
	n, err := body.ReadCloser.Read(p)
	if n > 0 {
		body.idle.received()
		if body.progress != nil {
			body.progress()
		}
	}
	return n, err
}
