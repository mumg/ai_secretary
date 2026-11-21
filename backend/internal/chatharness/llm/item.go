// Package llm implements the model-transport layer of the harness: the
// Responses API wire types, an SSE stream reader and a small retrying HTTP
// client. It mirrors the subset of codex-rs's codex-api / codex-client
// crates that the agent loop actually exercises.
package llm

import (
	"bytes"
	"encoding/json"
)

// Known Responses API item types. Anything else is preserved verbatim via the
// captured raw bytes and round-trips back to the server untouched.
const (
	ItemMessage              = "message"
	ItemReasoning            = "reasoning"
	ItemFunctionCall         = "function_call"
	ItemFunctionCallOutput   = "function_call_output"
	ItemCustomToolCall       = "custom_tool_call"
	ItemCustomToolCallOutput = "custom_tool_call_output"
)

// Item is one element of the request `input` array / one streamed output
// item. Decoded items keep their original bytes and are re-serialized
// verbatim, so unknown fields (encrypted_content, status, ...) survive a
// round trip. Items constructed locally (helpers below) serialize from the
// struct fields.
type Item struct {
	Type string `json:"type"`

	// message
	Role    string          `json:"role,omitempty"`
	Content json.RawMessage `json:"content,omitempty"`
	Phase   string          `json:"phase,omitempty"`

	// reasoning
	Summary json.RawMessage `json:"summary,omitempty"`

	// function_call / custom_tool_call
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"` // function_call: JSON object encoded as a string
	Input     string `json:"input,omitempty"`     // custom_tool_call: raw text

	// call outputs
	CallID string `json:"call_id,omitempty"`
	Output string `json:"output,omitempty"`

	// streamed item ids ("msg_...", "fc_...", ...)
	ID string `json:"id,omitempty"`

	raw json.RawMessage
}

func (it *Item) UnmarshalJSON(data []byte) error {
	type alias Item
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*it = Item(a)
	it.raw = append(json.RawMessage(nil), data...)
	return nil
}

func (it Item) MarshalJSON() ([]byte, error) {
	if it.raw != nil {
		return it.raw, nil
	}
	type alias Item
	return json.Marshal(alias(it))
}

type textPart struct {
	Type string `json:"type,omitempty"`
	Text string `json:"text"`
}

// NewTextMessage builds a message item with a single text content part.
func NewTextMessage(role, text string) Item {
	partType := "input_text"
	if role == "assistant" {
		partType = "output_text"
	}
	content, _ := json.Marshal([]textPart{{Type: partType, Text: text}})
	return Item{Type: ItemMessage, Role: role, Content: content}
}

// NewUserMessage builds a user message item.
func NewUserMessage(text string) Item { return NewTextMessage("user", text) }

// NewDeveloperMessage builds the instructions prefix item. codex-core sends
// instructions as the first developer input item rather than a top-level
// request field (core/src/client.rs:1220-1251).
func NewDeveloperMessage(text string) Item { return NewTextMessage("developer", text) }

// TextContent returns the concatenated text of a message item whose content
// is either a plain string or an array of text parts.
func (it Item) TextContent() string {
	if len(it.Content) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(it.Content, &s); err == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(it.Content, &parts); err == nil {
		var buf bytes.Buffer
		for _, p := range parts {
			buf.WriteString(p.Text)
		}
		return buf.String()
	}
	return ""
}

// NewFunctionCallOutput builds the item fed back to the model after running
// a function tool call.
func NewFunctionCallOutput(callID, output string) Item {
	return Item{Type: ItemFunctionCallOutput, CallID: callID, Output: output}
}

// NewCustomToolCallOutput builds the equivalent for freeform/custom tools.
func NewCustomToolCallOutput(callID, output string) Item {
	return Item{Type: ItemCustomToolCallOutput, CallID: callID, Output: output}
}
