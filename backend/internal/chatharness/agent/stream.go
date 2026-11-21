package agent

import (
	"context"
	"fmt"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/tools"
)

// sampleResult summarizes one model request.
type sampleResult struct {
	needsFollowUp bool
	lastMessage   string
}

type dispatch struct {
	done chan tools.Result
}

// consumeStream streams one model response: forwards deltas as events,
// records completed items into history, dispatches tool calls concurrently
// (outputs collected in call order) and accounts usage. Port of
// try_run_sampling_request + handle_output_item_done + drain_in_flight
// (turn.rs:3013-3956, stream_events_utils.rs:351-503, turn.rs:2976-3003).
//
// preemptCtx governs the HTTP stream only (steering kills it); tctx governs
// tool executions (they survive steering but die on interrupt).
func (s *Session) consumeStream(preemptCtx, tctx context.Context, turnID string, history *[]llm.Item, total *llm.Usage) (sampleResult, error) {
	instructions := s.cfg.Instructions
	if instructions == "" && s.cfg.Prompt != nil {
		instructions = s.cfg.Prompt.Instructions()
	}
	req := llm.BuildRequest(s.cfg.Model, instructions, *history, s.reg.Specs(), &llm.RequestOptions{
		ReasoningEffort: s.cfg.ReasoningEffort,
		PromptCacheKey:  s.cfg.PromptCacheKey,
	})
	if s.serial && req.ParallelToolCalls != nil {
		*req.ParallelToolCalls = false
	}
	sr, err := s.client.Stream(preemptCtx, &req)
	if err != nil {
		return sampleResult{}, err
	}
	defer sr.Close()

	res := sampleResult{}
	var items []llm.Item
	var calls []tools.Call
	var inFlight []*dispatch
	itemSeq := 0
	completed := false

	for !completed {
		ev, err := sr.Next(preemptCtx)
		if err != nil {
			if preemptCtx.Err() != nil && tctx.Err() == nil {
				// Steer preempted: drain tools and treat as follow-up so the
				// pending input joins the next request of the same turn.
				res.needsFollowUp = true
				break
			}
			return res, err
		}
		switch e := ev.(type) {
		case llm.ItemAdded:
			itemSeq++
			s.emit(ItemStarted{TurnID: turnID, ItemID: itemID(e.Item, itemSeq), Type: e.Item.Type, Phase: e.Item.Phase})

		case llm.TextDelta:
			s.emit(AgentMessageDelta{TurnID: turnID, ItemID: e.ItemID, Delta: e.Delta})

		case llm.SummaryDelta:
			s.emit(ReasoningDelta{TurnID: turnID, ItemID: e.ItemID, Delta: e.Delta})

		case llm.ReasoningDelta:
			s.emit(ReasoningDelta{TurnID: turnID, ItemID: e.ItemID, Delta: e.Delta})

		case llm.ItemDone:
			item := e.Item
			itemSeq++
			id := itemID(item, itemSeq)
			if s.serial {
				items = append(items, item)
			} else {
				*history = append(*history, item)
			}
			if call, ok := buildToolCall(item); ok {
				res.needsFollowUp = true
				if s.serial {
					calls = append(calls, call)
				} else {
					s.emit(ToolCallStarted{TurnID: turnID, CallID: call.CallID, Name: call.Name})
					inFlight = append(inFlight, s.startDispatch(tctx, call))
				}
			} else {
				if item.Type == llm.ItemMessage && item.Role == "assistant" && item.Phase != "commentary" {
					res.lastMessage = item.TextContent()
				}
				s.emit(ItemCompleted{TurnID: turnID, ItemID: id, Type: item.Type})
			}

		case llm.Completed:
			if s.serial && e.Incomplete {
				return res, &llm.APIError{Code: e.Reason, Message: "incomplete model response"}
			}
			if e.Usage != nil {
				total.Add(*e.Usage)
				s.emit(TokenCount{TurnID: turnID, Usage: *e.Usage, TurnUsage: *total})
			}
			// end_turn==false forces another request; end_turn absent falls
			// back to the no-tool-calls heuristic (needsFollowUp).
			if e.EndTurn != nil && !*e.EndTurn {
				res.needsFollowUp = true
			}
			completed = true

		case llm.Failed:
			return res, &llm.APIError{Code: e.Code, Message: e.Message, Retryable: e.Retryable}
		}
	}

	*history = append(*history, items...)
	// Embedded tools may change durable state. Only dispatch calls from a
	// complete response and stop as soon as the host hands off the turn.
	for _, call := range calls {
		if err := tctx.Err(); err != nil {
			return res, err
		}
		s.emit(ToolCallStarted{TurnID: turnID, CallID: call.CallID, Name: call.Name})
		if err := s.recordToolResult(turnID, history, s.reg.Execute(tctx, call)); err != nil {
			return res, err
		}
	}
	// Drain tool outputs in call order (FuturesOrdered semantics): outputs
	// enter history in the order the calls were made, regardless of
	// completion order.
	for _, d := range inFlight {
		if err := s.recordToolResult(turnID, history, <-d.done); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (s *Session) recordToolResult(turnID string, history *[]llm.Item, r tools.Result) error {
	if r.Call.Custom {
		*history = append(*history, llm.NewCustomToolCallOutput(r.Call.CallID, r.Output))
	} else {
		*history = append(*history, llm.NewFunctionCallOutput(r.Call.CallID, r.Output))
	}
	errText := ""
	if r.Err != nil {
		errText = r.Err.Error()
	}
	s.emit(ToolCallCompleted{TurnID: turnID, CallID: r.Call.CallID, Name: r.Call.Name, Success: r.Success, Error: errText})
	return r.Err
}

// startDispatch launches one tool execution. Tools run under the turn
// context: they survive steering preemption but are cancelled on interrupt.
func (s *Session) startDispatch(tctx context.Context, call tools.Call) *dispatch {
	d := &dispatch{done: make(chan tools.Result, 1)}
	go func() {
		d.done <- s.reg.Execute(tctx, call)
	}()
	return d
}

// buildToolCall parses a completed output item into a tool invocation
// (router::build_tool_call, core/src/tools/router.rs:278-347). Returns
// ok=false for non-tool items.
func buildToolCall(item llm.Item) (tools.Call, bool) {
	var call tools.Call
	switch item.Type {
	case llm.ItemFunctionCall:
		call = tools.Call{Name: item.Name, CallID: item.CallID, Arguments: item.Arguments}
	case llm.ItemCustomToolCall:
		call = tools.Call{Name: item.Name, CallID: item.CallID, Arguments: item.Input, Custom: true}
	default:
		return tools.Call{}, false
	}
	if call.CallID == "" {
		call.CallID = item.ID
	}
	return call, true
}

func itemID(item llm.Item, seq int) string {
	if item.ID != "" {
		return item.ID
	}
	return fmt.Sprintf("item_%d", seq)
}
