// Package chat runs model turns with the tools supplied by a chat host.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
)

var (
	ErrSessionBusy      = errors.New("session is currently processing another request")
	ErrPermissionDenied = errors.New("permission denied")
)

// ToolSpec describes a tool to the model. InputSchema is its JSON Schema.
type ToolSpec struct {
	Name        string
	Description string
	InputSchema map[string]any
}

type ToolCall struct {
	ID        string
	Name      string
	Arguments json.RawMessage
}

type ToolResult struct {
	CallID   string
	Content  string
	Metadata string
	IsError  bool
}

// Tool executes in the given chat session. The host validates arguments and
// permissions. Return ErrPermissionDenied to stop the turn. Other errors are
// sent to the model as tool results, so their messages should be safe to share.
type Tool struct {
	ToolSpec
	Execute func(ctx context.Context, sessionID string, call ToolCall) (ToolResult, error)
}

type Round struct {
	ToolCalls []ToolCall
	// ContinueAfterTools requests a new model round after the results are recorded.
	ContinueAfterTools bool
}

// Turn binds the tools available for one user message to the host's model and
// history. Next reads the current history, records the assistant response and
// returns any calls. RecordToolResults appends their outcomes before the next
// model round. The callbacks may stream responses to the client as they run.
type Turn struct {
	Tools []Tool
	Next  func(ctx context.Context, sessionID string, tools []ToolSpec) (Round, error)
	// RecordToolResults receives the host's context values without the turn's
	// cancellation or deadline, so it can persist outcomes for every call.
	RecordToolResults func(ctx context.Context, sessionID string, results []ToolResult) error
}

// Session runs one turn at a time. Reuse one instance per chat session and let
// the host store its history under the same ID across turns and restarts.
type Session struct {
	id   string
	busy atomic.Bool
}

func NewSession(id string) *Session {
	return &Session{id: id}
}

// Run handles a user message until the model finishes or an error stops the
// turn. Cancel ctx to stop requesting model rounds and starting tools.
func (s *Session) Run(ctx context.Context, turn Turn) error {
	if !s.busy.CompareAndSwap(false, true) {
		return ErrSessionBusy
	}
	defer s.busy.Store(false)

	if s.id == "" || turn.Next == nil || turn.RecordToolResults == nil {
		return errors.New("session ID, model and tool result recorder are required")
	}
	specs := make([]ToolSpec, 0, len(turn.Tools))
	available := make(map[string]Tool, len(turn.Tools))
	for _, tool := range turn.Tools {
		if tool.Name == "" || tool.Execute == nil {
			return errors.New("a tool name and executor are required")
		}
		if _, exists := available[tool.Name]; exists {
			return fmt.Errorf("duplicate tool name %q", tool.Name)
		}
		available[tool.Name] = tool
		specs = append(specs, tool.ToolSpec)
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		round, err := turn.Next(ctx, s.id, specs)
		if err != nil {
			return err
		}
		if len(round.ToolCalls) == 0 {
			return ctx.Err()
		}
		results, stop := s.executeTools(ctx, available, round.ToolCalls)
		if err := turn.RecordToolResults(context.WithoutCancel(ctx), s.id, results); err != nil {
			return fmt.Errorf("record tool results: %w", err)
		}
		if stop != nil {
			return stop
		}
		if !round.ContinueAfterTools {
			return ctx.Err()
		}
	}
}

func (s *Session) executeTools(ctx context.Context, available map[string]Tool, calls []ToolCall) ([]ToolResult, error) {
	results := make([]ToolResult, 0, len(calls))
	var stop error
	for _, call := range calls {
		if stop == nil {
			stop = ctx.Err()
		}
		var result ToolResult
		switch tool, exists := available[call.Name]; {
		case stop != nil:
			result = ToolResult{Content: "Tool execution canceled by user", IsError: true}
		case !exists:
			result = ToolResult{Content: fmt.Sprintf("Tool not found: %s", call.Name), IsError: true}
		default:
			var err error
			result, err = tool.Execute(ctx, s.id, call)
			if errors.Is(err, ErrPermissionDenied) {
				stop = ErrPermissionDenied
				err = ErrPermissionDenied
			}
			if err != nil {
				result = ToolResult{Content: err.Error(), IsError: true}
			}
		}
		result.CallID = call.ID
		results = append(results, result)
	}
	if stop == nil {
		stop = ctx.Err()
	}
	return results, stop
}
