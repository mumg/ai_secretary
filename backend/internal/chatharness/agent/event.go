// Package agent implements the LLM agent loop: submission admission, the
// per-turn sampling iteration (model stream → tool dispatch → next request),
// steering and interruption. It is a Go port of the pure loop essence of
// codex-rs's core/src/session and core/src/tasks — see
// docs/llm-engine-go-harness-research.md in the codex repo for the mapping.
package agent

import "github.com/mumg/ai_secretary/backend/internal/chatharness/llm"

// Event is the harness-facing event stream, a subset of codex's EventMsg.
type Event interface{ agentEvent() }

type TurnStarted struct{ TurnID string }

// SamplingStarted marks a new model request or a retry of a failed stream.
type SamplingStarted struct{ TurnID string }

type ItemStarted struct {
	TurnID string
	ItemID string
	Type   string
	Phase  string
}

type ItemCompleted struct {
	TurnID string
	ItemID string
	Type   string
}

// AgentMessageDelta streams assistant text deltas (EventMsg::
// AgentMessageContentDelta).
type AgentMessageDelta struct {
	TurnID string
	ItemID string
	Delta  string
}

// ReasoningDelta streams reasoning-summary / raw-reasoning deltas.
type ReasoningDelta struct {
	TurnID string
	ItemID string
	Delta  string
}

type ToolCallStarted struct {
	TurnID string
	CallID string
	Name   string
}

type ToolCallCompleted struct {
	TurnID  string
	CallID  string
	Name    string
	Success bool
	Error   string // fatal error text, empty otherwise
}

// TokenCount reports per-response usage plus the turn cumulative.
type TokenCount struct {
	TurnID    string
	Usage     llm.Usage
	TurnUsage llm.Usage
}

type TurnCompleted struct {
	TurnID      string
	LastMessage string
	Usage       llm.Usage
}

type TurnAborted struct {
	TurnID string
	Reason string
}

type TurnFailed struct {
	TurnID string
	Err    string
}

func (TurnStarted) agentEvent()       {}
func (SamplingStarted) agentEvent()   {}
func (ItemStarted) agentEvent()       {}
func (ItemCompleted) agentEvent()     {}
func (AgentMessageDelta) agentEvent() {}
func (ReasoningDelta) agentEvent()    {}
func (ToolCallStarted) agentEvent()   {}
func (ToolCallCompleted) agentEvent() {}
func (TokenCount) agentEvent()        {}
func (TurnCompleted) agentEvent()     {}
func (TurnAborted) agentEvent()       {}
func (TurnFailed) agentEvent()        {}
