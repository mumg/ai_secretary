package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"
)

// Decision is an approval verdict.
type Decision int

const (
	Approve Decision = iota
	Deny
)

// Approver is an optional hook called before every tool execution. Returning
// Deny produces a failing call output carrying the reason. It collapses
// codex's whole approvals.rs machinery (policies, escalation, memoization)
// into one callback.
type Approver func(ctx context.Context, call Call) (Decision, string)

// Result is the outcome of one dispatched call. It always yields a
// model-visible output, even on failure — the never-drop-a-call invariant
// that keeps the model from hanging on an orphaned function_call.
type Result struct {
	Call    Call
	Output  string
	Success bool
	// Err is non-nil only for FatalError aborts; the turn then stops.
	Err error
}

// Registry holds the tool set for a session.
type Registry struct {
	mu     sync.RWMutex
	byName map[string]Tool
	order  []string

	// Approver, when set, is consulted before every execution.
	Approver Approver

	// MaxOutputChars truncates tool outputs before they enter the context
	// window (0 = unlimited). A cheap stand-in for codex's per-tool token
	// budgets and output-truncation policies.
	MaxOutputChars int

	gate sync.RWMutex // parallel-admission lock
}

// NewRegistry builds an empty registry.
func NewRegistry() *Registry {
	return &Registry{byName: map[string]Tool{}}
}

// Register adds a tool; empty and duplicate names are rejected.
func (r *Registry) Register(t Tool) error {
	name := t.Spec().Name
	if name == "" {
		return fmt.Errorf("tools: tool with empty name")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.byName[name]; dup {
		return fmt.Errorf("tools: duplicate tool %q", name)
	}
	r.byName[name] = t
	r.order = append(r.order, name)
	return nil
}

// Specs returns the wire-form declarations in registration order.
func (r *Registry) Specs() []json.RawMessage {
	r.mu.RLock()
	defer r.mu.RUnlock()
	specs := make([]json.RawMessage, 0, len(r.order))
	for _, name := range r.order {
		specs = append(specs, r.byName[name].Spec().JSON())
	}
	return specs
}

func (r *Registry) lookup(name string) Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byName[name]
}

// Execute runs one call through approval, the parallel-admission gate and
// the tool itself, mapping every failure to a model-visible output (unless
// fatal). Panics inside handlers become failing outputs.
func (r *Registry) Execute(ctx context.Context, call Call) (res Result) {
	res = Result{Call: call}

	tool := r.lookup(call.Name)
	if tool == nil {
		res.Output = fmt.Sprintf("error: unknown tool %q", call.Name)
		return res
	}
	if r.Approver != nil {
		if d, reason := r.Approver(ctx, call); d == Deny {
			res.Output = "error: denied by approver"
			if reason != "" {
				res.Output += ": " + reason
			}
			return res
		}
	}

	// Admission: parallel tools hold the read lock (run concurrently with
	// other parallel tools); non-parallel tools hold the write lock.
	if pt, ok := tool.(ParallelTool); ok && pt.SupportsParallelToolCalls() {
		r.gate.RLock()
		defer r.gate.RUnlock()
	} else {
		r.gate.Lock()
		defer r.gate.Unlock()
	}

	out, err := run(tool, ctx, call)
	if err != nil {
		var fatal *FatalError
		if errors.As(err, &fatal) {
			res.Err = fatal
			res.Output = "error: fatal tool failure"
			return res
		}
		res.Output = "error: " + err.Error()
		return res
	}
	res.Output, res.Success = out.Output, out.Success
	if r.MaxOutputChars > 0 {
		if truncated, n := truncateUTF8(res.Output, r.MaxOutputChars); n > r.MaxOutputChars {
			res.Output = truncated + fmt.Sprintf("\n... [output truncated: %d of %d bytes]", r.MaxOutputChars, n)
		}
	}
	return res
}

func run(t Tool, ctx context.Context, call Call) (out Output, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = &RespondToModelError{Msg: fmt.Sprintf("tool panicked: %v", p)}
		}
	}()
	return t.Handle(ctx, call)
}

// truncateUTF8 cuts s to at most n bytes on a rune boundary and reports the
// original byte length.
func truncateUTF8(s string, n int) (string, int) {
	orig := len(s)
	if orig <= n {
		return s, orig
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], orig
}
