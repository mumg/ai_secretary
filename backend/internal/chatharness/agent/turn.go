package agent

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/tools"
)

var ErrIterationLimit = errors.New("agent: sampling iteration limit reached")

// runTurn executes one turn: iterate sampling requests until the model
// produces a terminal answer (no tool calls, end_turn) or the turn is
// cancelled. Port of run_turn + run_turns
// (core/src/session/turn.rs:218, core/src/tasks/regular.rs:53).
func (s *Session) runTurn(tctx context.Context, turnID string, history *[]llm.Item) (string, llm.Usage, error) {
	var total llm.Usage
	var lastMessage string
	for iter := 0; iter < s.cfg.MaxIterations; iter++ {
		// Steering input drains into history between model requests
		// (turn.rs:559-570).
		for _, t := range s.takePending() {
			*history = append(*history, llm.NewUserMessage(t))
		}
		res, err := s.runSamplingRequest(tctx, turnID, history, &total)
		if err != nil {
			return lastMessage, total, err
		}
		lastMessage = res.lastMessage
		// A steer that raced turn completion re-enters sampling on the same
		// turn (tasks/mod.rs:502-517).
		if !res.needsFollowUp && !s.hasPending() {
			return lastMessage, total, nil
		}
	}
	return lastMessage, total, fmt.Errorf("%w (%d)", ErrIterationLimit, s.cfg.MaxIterations)
}

func (s *Session) takePending() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pending
	s.pending = nil
	return p
}

func (s *Session) hasPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending) > 0
}

// runSamplingRequest sends one model request and consumes its stream.
// Stream failures are retried here (turn-level retries, ResponsesStreamRetryState);
// steering preempts only the in-flight request via the preempt context,
// never the turn itself (turn.rs:2018-2223).
func (s *Session) runSamplingRequest(tctx context.Context, turnID string, history *[]llm.Item, total *llm.Usage) (sampleResult, error) {
	var lastErr error
	for attempt := 0; attempt <= s.cfg.StreamMaxRetries; attempt++ {
		if attempt > 0 {
			if err := streamBackoff(tctx, attempt, lastErr); err != nil {
				return sampleResult{}, err
			}
		}
		if s.serial {
			s.emit(SamplingStarted{TurnID: turnID})
			res, err := s.consumeStream(tctx, tctx, turnID, history, total)
			var fatal *tools.FatalError
			if errors.As(err, &fatal) || !llm.Retriable(err) {
				return res, err
			}
			lastErr = err
			continue
		}

		preemptCtx, preemptCancel := context.WithCancel(tctx)
		// Steer watcher: cancel the in-flight HTTP request the moment user
		// input lands (input_queue.rs:342-362 watch_user_input).
		watcherDone := make(chan struct{})
		go func() {
			defer close(watcherDone)
			select {
			case <-s.steer:
				preemptCancel()
			case <-preemptCtx.Done():
			}
		}()

		res, err := s.consumeStream(preemptCtx, tctx, turnID, history, total)

		// Capture the preempt verdict BEFORE cancelling the context —
		// otherwise every stream error would masquerade as a steer.
		preempted := preemptCtx.Err() != nil && tctx.Err() == nil
		preemptCancel()
		<-watcherDone

		if err == nil {
			return res, nil
		}
		if tctx.Err() != nil {
			return res, tctx.Err()
		}
		if preempted {
			// Preempted by a steer: fold the input into the next iteration
			// of the same turn (turn.rs:2210-2219).
			res.needsFollowUp = true
			return res, nil
		}
		if !llm.Retriable(err) {
			return res, err
		}
		lastErr = err
	}
	return sampleResult{}, fmt.Errorf("agent: stream failed after %d retries: %w", s.cfg.StreamMaxRetries, lastErr)
}

// streamBackoff waits 1s*2^(attempt-1) (capped 30s) with ±10% jitter,
// honoring a longer server-directed Retry-After.
func streamBackoff(ctx context.Context, attempt int, cause error) error {
	delay := time.Second << (attempt - 1)
	if delay > 30*time.Second {
		delay = 30 * time.Second
	}
	var he *llm.HTTPError
	if errors.As(cause, &he) && he.RetryAfter > delay {
		delay = he.RetryAfter
	}
	jitter := time.Duration(float64(delay) * (0.9 + 0.2*rand.Float64()))
	t := time.NewTimer(jitter)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
