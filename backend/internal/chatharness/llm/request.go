package llm

import "encoding/json"

// Reasoning configures reasoning effort/summary for a request.
type Reasoning struct {
	Effort  string `json:"effort,omitempty"`
	Summary string `json:"summary,omitempty"`
}

// RequestOptions carries the optional knobs of BuildRequest.
type RequestOptions struct {
	ReasoningEffort  string
	ReasoningSummary string
	PromptCacheKey   string
	MaxOutputTokens  int
	ServiceTier      string
}

// Request is the body of POST /responses. The server is treated as stateless
// (store=false, stream=true) and every request carries the full history —
// the protocol essence extracted from codex's ResponsesApiRequest
// (codex-api/src/common.rs:325).
type Request struct {
	Model             string            `json:"model"`
	Stream            bool              `json:"stream"`
	Input             []Item            `json:"input"`
	Tools             []json.RawMessage `json:"tools,omitempty"`
	ToolChoice        string            `json:"tool_choice,omitempty"`
	ParallelToolCalls *bool             `json:"parallel_tool_calls,omitempty"`
	Reasoning         *Reasoning        `json:"reasoning,omitempty"`
	Store             *bool             `json:"store,omitempty"`
	Include           []string          `json:"include,omitempty"`
	PromptCacheKey    string            `json:"prompt_cache_key,omitempty"`
	MaxOutputTokens   int               `json:"max_output_tokens,omitempty"`
	ServiceTier       string            `json:"service_tier,omitempty"`
}

// BuildRequest assembles the request the way codex-core does: instructions
// are prepended as a developer message, tools are pre-serialized schemas and
// tool_choice/parallel_tool_calls are set only when tools exist.
func BuildRequest(model, instructions string, history []Item, tools []json.RawMessage, opts *RequestOptions) Request {
	input := make([]Item, 0, len(history)+1)
	if instructions != "" {
		input = append(input, NewDeveloperMessage(instructions))
	}
	input = append(input, history...)

	store := false
	req := Request{
		Model:   model,
		Stream:  true,
		Input:   input,
		Tools:   tools,
		Store:   &store,
		Include: []string{"reasoning.encrypted_content"},
	}
	if len(tools) > 0 {
		req.ToolChoice = "auto"
		parallel := true
		req.ParallelToolCalls = &parallel
	}
	if opts != nil {
		if opts.ReasoningEffort != "" {
			req.Reasoning = &Reasoning{
				Effort:  opts.ReasoningEffort,
				Summary: opts.ReasoningSummary,
			}
		}
		req.PromptCacheKey = opts.PromptCacheKey
		req.MaxOutputTokens = opts.MaxOutputTokens
		req.ServiceTier = opts.ServiceTier
	}
	return req
}
