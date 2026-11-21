package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/prompt"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/tools"
)

// ErrInterrupted is returned by Run/Wait when the turn was interrupted.
var ErrInterrupted = errors.New("agent: turn interrupted")

// Config configures a Session.
type Config struct {
	Model           string
	Instructions    string
	ReasoningEffort string
	PromptCacheKey  string
	// Prompt supplies fallback instructions and an optional first history item.
	Prompt *prompt.Pack
	// MaxIterations caps sampling iterations per turn (safety valve).
	MaxIterations int
	// StreamMaxRetries caps turn-level retries of a failed stream.
	StreamMaxRetries int
}

func (c *Config) fill() {
	if c.MaxIterations <= 0 {
		c.MaxIterations = 50
	}
	if c.StreamMaxRetries <= 0 {
		c.StreamMaxRetries = 5
	}
}

// Session runs one conversation against one model with a fixed tool set.
// Concurrency model mirrors codex's SessionIo: a bounded submission queue
// consumed by a single loop goroutine (the only writer of session state),
// one active-turn slot, and an unbounded outgoing event queue.
type Session struct {
	cfg    Config
	client *llm.Client
	reg    *tools.Registry

	ctx    context.Context
	cancel context.CancelFunc

	prompts chan promptReq

	mu      sync.Mutex
	active  *turnHandle
	pending []string
	steer   chan struct{} // wakeup for steering input arriving mid-turn

	historyMu       sync.Mutex
	history         []llm.Item
	historyRevision uint64

	turnSeq atomic.Int64

	waitMu   sync.Mutex
	waitCh   map[string]chan error
	waitDone map[string]error

	eventsOut chan Event
	eq        *eventQueue
	onEvent   func(Event)
	serial    bool

	wg sync.WaitGroup
}

// RunTurn runs a single turn on the caller's goroutine. Host tools run in
// response order, allowing them to share a transaction with the caller.
func RunTurn(ctx context.Context, cfg Config, client *llm.Client, reg *tools.Registry, input []llm.Item, onEvent func(Event)) (string, error) {
	cfg.fill()
	s := &Session{cfg: cfg, client: client, reg: reg, onEvent: onEvent, serial: true}
	history := append(cfg.initialHistory(), input...)
	answer, _, err := s.runTurn(ctx, "turn-1", &history)
	return answer, err
}

func (c Config) initialHistory() []llm.Item {
	if c.Prompt != nil {
		if item, ok := c.Prompt.UserItem(); ok {
			return []llm.Item{item}
		}
	}
	return nil
}

type promptReq struct {
	text  string
	reply chan promptResult
}

type promptResult struct {
	id  string
	err error
}

type turnHandle struct {
	id     string
	cancel context.CancelFunc
}

// New creates a session and starts its loops.
func New(cfg Config, client *llm.Client, reg *tools.Registry) *Session {
	cfg.fill()
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{
		cfg:       cfg,
		client:    client,
		reg:       reg,
		ctx:       ctx,
		cancel:    cancel,
		prompts:   make(chan promptReq, 64),
		steer:     make(chan struct{}, 1),
		waitCh:    map[string]chan error{},
		waitDone:  map[string]error{},
		eventsOut: make(chan Event, 128),
		history:   cfg.initialHistory(),
	}
	s.eq = newEventQueue(s.eventsOut)
	s.wg.Add(2)
	go s.promptLoop()
	go func() {
		defer s.wg.Done()
		s.eq.pump()
	}()
	return s
}

// Events returns the harness-facing event stream. It is closed after Close
// has drained everything.
func (s *Session) Events() <-chan Event { return s.eventsOut }

// Prompt submits user input StartOrSteer-style (session/turn_input.rs): it
// starts a turn when idle and steers the active turn otherwise. It returns
// the turn id the input was routed to; the reply fires on admission, not on
// turn completion — use Run or Wait for that.
func (s *Session) Prompt(text string) (string, error) {
	pr := promptReq{text: text, reply: make(chan promptResult, 1)}
	select {
	case s.prompts <- pr:
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	}
	select {
	case res := <-pr.reply:
		return res.id, res.err
	case <-s.ctx.Done():
		return "", s.ctx.Err()
	}
}

// Run submits input and blocks until the routed turn reaches a terminal
// event. Interrupted turns return ErrInterrupted; failed turns return the
// error. Events keep flowing to Events() regardless.
func (s *Session) Run(ctx context.Context, text string) error {
	id, err := s.Prompt(text)
	if err != nil {
		return err
	}
	return s.Wait(ctx, id)
}

// Wait blocks until the given turn completes, aborts or fails.
func (s *Session) Wait(ctx context.Context, turnID string) error {
	s.waitMu.Lock()
	if err, ok := s.waitDone[turnID]; ok {
		s.waitMu.Unlock()
		return err
	}
	ch := s.waitCh[turnID]
	if ch == nil {
		ch = make(chan error, 1)
		s.waitCh[turnID] = ch
	}
	s.waitMu.Unlock()

	select {
	case err := <-ch:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Interrupt aborts the active turn, if any.
func (s *Session) Interrupt() {
	s.mu.Lock()
	a := s.active
	s.mu.Unlock()
	if a != nil {
		a.cancel()
	}
}

// Close shuts the session down and waits for its loops to finish. Remaining
// buffered events are still delivered; the events channel is closed last.
func (s *Session) Close() {
	s.cancel()
	s.eq.close() // let the pump drain and exit before we wait on it
	s.wg.Wait()
}

func (s *Session) promptLoop() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case pr := <-s.prompts:
			id, err := s.admit(pr.text)
			pr.reply <- promptResult{id: id, err: err}
		}
	}
}

// admit routes one input: steer when a turn is active, otherwise start a new
// turn. Caller: promptLoop only — the single writer of session state.
func (s *Session) admit(text string) (string, error) {
	s.mu.Lock()
	if s.active != nil {
		id := s.active.id
		s.pending = append(s.pending, text)
		s.mu.Unlock()
		s.signalSteer()
		return id, nil
	}
	s.mu.Unlock()

	s.startTurn(text)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == nil {
		return "", fmt.Errorf("agent: failed to start turn")
	}
	return s.active.id, nil
}

func (s *Session) signalSteer() {
	select {
	case s.steer <- struct{}{}:
	default:
	}
}

// startTurn reserves the turn slot synchronously, snapshots the conversation
// history and launches the turn goroutine.
func (s *Session) startTurn(initial string) {
	id := fmt.Sprintf("turn-%d", s.turnSeq.Add(1))
	tctx, cancel := context.WithCancel(s.ctx)

	s.mu.Lock()
	if s.active != nil {
		cancel()
		return
	}
	s.active = &turnHandle{id: id, cancel: cancel}
	s.mu.Unlock()

	s.historyMu.Lock()
	base := len(s.history)
	history := make([]llm.Item, base, base+8)
	copy(history, s.history)
	s.historyMu.Unlock()
	history = append(history, llm.NewUserMessage(initial))

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.emit(TurnStarted{TurnID: id})
		last, usage, err := s.runTurn(tctx, id, &history)
		s.finishTurn(tctx, id, base, last, usage, err, &history)
	}()
}

// finishTurn merges the turn-local history back, emits the terminal event
// and resolves waiters; queued input that lost the completion race starts a
// new turn (codex on_task_finished / maybe_start_turn_for_pending_work).
func (s *Session) finishTurn(tctx context.Context, id string, base int, last string, usage llm.Usage, err error, history *[]llm.Item) {
	s.historyMu.Lock()
	if base <= len(s.history) {
		s.history = append(s.history, (*history)[base:]...)
		s.historyRevision++
	}
	s.historyMu.Unlock()

	s.mu.Lock()
	if s.active != nil && s.active.id == id {
		s.active = nil
	}
	s.mu.Unlock()

	var terr error
	switch {
	case tctx.Err() != nil:
		s.emit(TurnAborted{TurnID: id, Reason: "interrupted"})
		terr = ErrInterrupted
	case err != nil:
		s.emit(TurnFailed{TurnID: id, Err: err.Error()})
		terr = err
	default:
		s.emit(TurnCompleted{TurnID: id, LastMessage: last, Usage: usage})
	}
	s.resolveWaiter(id, terr)

	s.mu.Lock()
	pend := s.pending
	s.pending = nil
	s.mu.Unlock()
	if len(pend) > 0 && s.ctx.Err() == nil {
		s.startTurn(strings.Join(pend, "\n\n"))
	}
}

func (s *Session) resolveWaiter(id string, err error) {
	s.waitMu.Lock()
	defer s.waitMu.Unlock()
	if ch, ok := s.waitCh[id]; ok {
		delete(s.waitCh, id)
		ch <- err
		return
	}
	s.waitDone[id] = err
	if len(s.waitDone) > 256 { // bound the completed-turns registry
		for k := range s.waitDone {
			delete(s.waitDone, k)
			break
		}
	}
}

func (s *Session) emit(e Event) {
	if s.serial {
		if s.onEvent != nil {
			s.onEvent(e)
		}
		return
	}
	s.eq.push(e)
}

// eventQueue is an unbounded event buffer feeding eventsOut, mirroring
// codex's unbounded rx_event: emitting a terminal event must never block the
// turn goroutine.
type eventQueue struct {
	mu     sync.Mutex
	q      []Event
	ready  chan struct{}
	closed bool
	out    chan<- Event
}

func newEventQueue(out chan<- Event) *eventQueue {
	return &eventQueue{ready: make(chan struct{}, 1), out: out}
}

func (q *eventQueue) push(e Event) {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return
	}
	q.q = append(q.q, e)
	q.mu.Unlock()
	q.signal()
}

func (q *eventQueue) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

func (q *eventQueue) pump() {
	for {
		q.mu.Lock()
		if len(q.q) == 0 {
			done := q.closed
			q.mu.Unlock()
			if done {
				close(q.out)
				return
			}
			<-q.ready
			continue
		}
		e := q.q[0]
		q.q = q.q[1:]
		q.mu.Unlock()
		q.out <- e
	}
}

func (q *eventQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	q.signal()
}
