// Package tools defines the harness tool contract and the dispatch machinery
// around it. It mirrors codex-rs's codex_tools crate (ToolExecutor, ToolSpec,
// FunctionCallError — tools/src/tool_executor.rs:106) reduced to what an
// external-tools harness needs.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
)

// Spec is the model-visible declaration of a tool; it serializes directly
// into the request's `tools` array.
type Spec struct {
	Type        string          `json:"type"` // "function" or "custom"
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Strict      bool            `json:"strict"`
	Parameters  json.RawMessage `json:"parameters,omitempty"` // JSON Schema (function tools)
	Format      *Format         `json:"format,omitempty"`     // grammar (custom tools)
}

// Format describes a freeform/custom tool's expected input.
type Format struct {
	Type       string `json:"type"` // e.g. "text/plain"
	Syntax     string `json:"syntax,omitempty"`
	Definition string `json:"definition,omitempty"`
}

// JSON returns the wire form used in the request.
func (s Spec) JSON() json.RawMessage {
	b, _ := json.Marshal(s)
	return b
}

// Call is one invocation produced by parsing a model output item.
type Call struct {
	Name      string
	CallID    string
	Arguments string // function: JSON object encoded as string; custom: raw text
	Custom    bool   // true => custom_tool_call semantics
}

// Args unmarshals the arguments of a function call into v.
func (c Call) Args(v any) error {
	if c.Custom {
		return fmt.Errorf("custom tool call has no JSON arguments")
	}
	return json.Unmarshal([]byte(c.Arguments), v)
}

// Output is what a tool returns to the model.
type Output struct {
	Output  string // text fed back as the call output item
	Success bool   // used for events/logging only
}

// Text builds a successful plain-text output.
func Text(s string) Output { return Output{Output: s, Success: true} }

// RespondToModelError marks a recoverable failure: the message becomes a
// failing call output and the turn continues (codex
// FunctionCallError::RespondToModel — tools/src/function_call_error.rs:6).
type RespondToModelError struct{ Msg string }

func (e *RespondToModelError) Error() string { return e.Msg }

// FatalError aborts the whole turn (codex FunctionCallError::Fatal).
type FatalError struct{ Err error }

func (e *FatalError) Error() string { return e.Err.Error() }
func (e *FatalError) Unwrap() error { return e.Err }

// Tool is the contract every harness tool implements. It corresponds to
// codex's ToolExecutor: a name+schema the model sees and one async handler.
type Tool interface {
	// Spec returns the model-visible declaration.
	Spec() Spec

	// Handle runs one invocation. Return *RespondToModelError for recoverable
	// failures and *FatalError to abort the turn; plain errors are treated as
	// RespondToModel.
	Handle(ctx context.Context, call Call) (Output, error)
}

// ParallelTool opts into concurrent execution with other parallel tools;
// non-parallel tools run exclusively (codex's RwLock admission,
// core/src/tools/parallel.rs:320-344).
type ParallelTool interface {
	Tool
	SupportsParallelToolCalls() bool
}
