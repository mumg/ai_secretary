package llm

import (
	"encoding/json"
	"fmt"
)

// StreamEvent is the decoded form of one SSE `data:` payload (or one
// WebSocket text frame) from the Responses API. Only the events the loop
// consumes are modeled; everything else is ignored by the parser, matching
// the ignored set in codex-api/src/sse/responses.rs:565-577.
type StreamEvent interface{ streamEvent() }

// Created maps response.created.
type Created struct{ ResponseID string }

// ItemAdded maps response.output_item.added.
type ItemAdded struct{ Item Item }

// ItemDone maps response.output_item.done — the authoritative, fully
// populated item; function-call arguments are read from here (argument
// deltas are ignored by design).
type ItemDone struct{ Item Item }

// TextDelta maps response.output_text.delta.
type TextDelta struct {
	ItemID string
	Delta  string
}

// SummaryDelta maps response.reasoning_summary_text.delta.
type SummaryDelta struct {
	ItemID       string
	SummaryIndex int
	Delta        string
}

// SummaryPartAdded maps response.reasoning_summary_part.added.
type SummaryPartAdded struct{ ItemID string }

// ReasoningDelta maps response.reasoning_text.delta (raw chain of thought).
type ReasoningDelta struct {
	ItemID string
	Delta  string
}

// Completed maps response.completed (and response.incomplete, flagged).
// EndTurn is nil when the server does not send it; the loop then falls back
// to the "no tool calls ⇒ done" heuristic.
type Completed struct {
	ResponseID string
	Usage      *Usage
	EndTurn    *bool
	Incomplete bool
	Reason     string // incomplete_details.reason
}

// Failed maps response.failed / top-level error events.
type Failed struct {
	Code      string
	Message   string
	Retryable bool
}

func (Created) streamEvent()          {}
func (ItemAdded) streamEvent()        {}
func (ItemDone) streamEvent()         {}
func (TextDelta) streamEvent()        {}
func (SummaryDelta) streamEvent()     {}
func (SummaryPartAdded) streamEvent() {}
func (ReasoningDelta) streamEvent()   {}
func (Completed) streamEvent()        {}
func (Failed) streamEvent()           {}

// Usage is the token accounting block of response.completed, flattened from
// the nested *_tokens_details objects.
type Usage struct {
	InputTokens     int `json:"input_tokens"`
	CachedTokens    int `json:"-"`
	OutputTokens    int `json:"output_tokens"`
	ReasoningTokens int `json:"-"`
	TotalTokens     int `json:"total_tokens"`
}

func (u *Usage) UnmarshalJSON(data []byte) error {
	type wire struct {
		InputTokens        int `json:"input_tokens"`
		InputTokensDetails *struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
		OutputTokens        int `json:"output_tokens"`
		OutputTokensDetails *struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"output_tokens_details"`
		TotalTokens int `json:"total_tokens"`
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	u.InputTokens = w.InputTokens
	u.OutputTokens = w.OutputTokens
	u.TotalTokens = w.TotalTokens
	if w.InputTokensDetails != nil {
		u.CachedTokens = w.InputTokensDetails.CachedTokens
	}
	if w.OutputTokensDetails != nil {
		u.ReasoningTokens = w.OutputTokensDetails.ReasoningTokens
	}
	return nil
}

// Add accumulates another usage report into u.
func (u *Usage) Add(o Usage) {
	u.InputTokens += o.InputTokens
	u.CachedTokens += o.CachedTokens
	u.OutputTokens += o.OutputTokens
	u.ReasoningTokens += o.ReasoningTokens
	u.TotalTokens += o.TotalTokens
}

// APIError is a Failed event surfaced as an error value.
type APIError struct {
	Code      string
	Message   string
	Retryable bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("llm: api error (%s): %s", e.Code, e.Message)
}

// ParseStreamEvent decodes one SSE data payload. Unknown event types return
// (nil, nil).
func ParseStreamEvent(data []byte) (StreamEvent, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("decode stream event: %w", err)
	}
	switch head.Type {
	case "response.created":
		var e struct {
			Response struct {
				ID string `json:"id"`
			} `json:"response"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return Created{ResponseID: e.Response.ID}, nil

	case "response.output_item.added", "response.output_item.done":
		var e struct {
			Item json.RawMessage `json:"item"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		var item Item
		if err := item.UnmarshalJSON(e.Item); err != nil {
			return nil, err
		}
		if head.Type == "response.output_item.added" {
			return ItemAdded{Item: item}, nil
		}
		return ItemDone{Item: item}, nil

	case "response.output_text.delta":
		var e struct {
			ItemID string `json:"item_id"`
			Delta  string `json:"delta"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return TextDelta{ItemID: e.ItemID, Delta: e.Delta}, nil

	case "response.reasoning_summary_text.delta":
		var e struct {
			ItemID       string `json:"item_id"`
			SummaryIndex int    `json:"summary_index"`
			Delta        string `json:"delta"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return SummaryDelta{ItemID: e.ItemID, SummaryIndex: e.SummaryIndex, Delta: e.Delta}, nil

	case "response.reasoning_summary_part.added":
		var e struct {
			ItemID string `json:"item_id"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return SummaryPartAdded{ItemID: e.ItemID}, nil

	case "response.reasoning_text.delta":
		var e struct {
			ItemID string `json:"item_id"`
			Delta  string `json:"delta"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return ReasoningDelta{ItemID: e.ItemID, Delta: e.Delta}, nil

	case "response.completed", "response.incomplete":
		var e struct {
			Response struct {
				ID                string `json:"id"`
				Usage             *Usage `json:"usage"`
				EndTurn           *bool  `json:"end_turn"`
				IncompleteDetails *struct {
					Reason string `json:"reason"`
				} `json:"incomplete_details"`
			} `json:"response"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		ev := Completed{
			ResponseID: e.Response.ID,
			Usage:      e.Response.Usage,
			EndTurn:    e.Response.EndTurn,
			Incomplete: head.Type == "response.incomplete",
		}
		if e.Response.IncompleteDetails != nil {
			ev.Reason = e.Response.IncompleteDetails.Reason
		}
		return ev, nil

	case "response.failed":
		var e struct {
			Response struct {
				Error *struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			} `json:"response"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		code, msg := "", "response failed"
		if e.Response.Error != nil {
			code, msg = e.Response.Error.Code, e.Response.Error.Message
		}
		return Failed{Code: code, Message: msg, Retryable: retryableCode(code)}, nil

	case "error":
		var e struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return nil, err
		}
		return Failed{Code: e.Code, Message: e.Message, Retryable: retryableCode(e.Code)}, nil
	}
	return nil, nil
}

func retryableCode(code string) bool {
	switch code {
	case "rate_limit_exceeded", "slow_down", "server_error", "temporarily_unavailable", "upstream_error":
		return true
	}
	return false
}
