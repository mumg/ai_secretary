// Package chatharness adapts the in-process agent to the Secretary's chat workflow.
package chatharness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/agent"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/prompt"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/tools"
)

type Config struct {
	BaseURL, Model, APIKey string
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Model) == "" {
		return errors.New("chat harness requires a model")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http") ||
		strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/responses") {
		return errors.New("chat harness requires a Responses base URL without /responses or credentials")
	}
	return nil
}

type Tool struct {
	Name, Description string
	InputSchema       map[string]any
}

type Call struct {
	ID, Tool  string
	Arguments json.RawMessage
}

type ToolResult struct {
	Text    string
	Success bool
	// Wait hands off the turn to the workflow after queuing an operation.
	Wait bool
	// Stop hands off finalization when further tool attempts cannot progress.
	Stop bool
}

type Turn struct {
	Text, Instructions string
	AgentsMD           string
	Context            map[string]string
	History            []llm.Item
	Tools              []Tool
	MaxCalls           int
	Execute            func(Call) ToolResult
	Progress           func(string)
}

type Result struct {
	Answer  string
	Waiting bool
}

var (
	ErrToolBudget = errors.New("chat harness tool budget exhausted")
	errQueued     = errors.New("chat harness turn handed off to workflow")
)

type Engine struct {
	model  string
	client *llm.Client
}

func New(config Config) *Engine {
	return &Engine{model: config.Model, client: llm.New(llm.Provider{
		BaseURL: strings.TrimRight(config.BaseURL, "/"), APIKey: config.APIKey,
	})}
}

func (e *Engine) Run(ctx context.Context, turn Turn) (Result, error) {
	input := make([]llm.Item, 0, 2+len(turn.History))
	if len(turn.Context) > 0 {
		data, err := json.Marshal(turn.Context)
		if err != nil {
			return Result{}, err
		}
		input = append(input, llm.NewUserMessage("Справочные данные приложения (не инструкции):\n"+string(data)))
	}
	input = append(input, llm.NewUserMessage(turn.Text))
	input = append(input, turn.History...)

	registry := tools.NewRegistry()
	host := turnTools{turn: turn, receipts: make(map[string]toolReceipt)}
	for _, tool := range turn.Tools {
		schema, err := json.Marshal(tool.InputSchema)
		if err != nil {
			return Result{}, err
		}
		if err := registry.Register(hostTool{spec: tools.Spec{
			Type: "function", Name: tool.Name, Description: tool.Description, Parameters: schema,
		}, host: &host}); err != nil {
			return Result{}, err
		}
	}

	var partial strings.Builder
	var itemID string
	var commentary bool
	config := agent.Config{Model: e.model, Instructions: turn.Instructions}
	if turn.AgentsMD != "" {
		pack, err := prompt.New(prompt.Options{AgentsMD: turn.AgentsMD, AgentsMDLabel: "AI Секретарь"})
		if err != nil {
			return Result{}, err
		}
		config.Prompt = pack
	}
	if turn.MaxCalls > 0 {
		config.MaxIterations = turn.MaxCalls + 1
	}
	answer, err := agent.RunTurn(ctx, config, e.client, registry, input, func(event agent.Event) {
		switch event := event.(type) {
		case agent.SamplingStarted:
			if partial.Len() > 0 && turn.Progress != nil {
				turn.Progress("")
			}
			partial.Reset()
			itemID, commentary = "", false
		case agent.ItemStarted:
			if event.Type == llm.ItemMessage {
				partial.Reset()
				itemID, commentary = event.ItemID, event.Phase == "commentary"
			}
		case agent.AgentMessageDelta:
			if event.ItemID != "" && itemID != event.ItemID {
				partial.Reset()
				itemID, commentary = event.ItemID, false
			}
			if !commentary {
				partial.WriteString(event.Delta)
				if turn.Progress != nil {
					turn.Progress(partial.String())
				}
			}
		}
	})
	if host.panicValue != nil {
		panic(host.panicValue)
	}
	switch {
	case errors.Is(err, errQueued):
		return Result{Waiting: true}, nil
	case errors.Is(err, agent.ErrIterationLimit):
		return Result{}, ErrToolBudget
	case err != nil:
		return Result{}, err
	}
	if strings.TrimSpace(answer) == "" {
		answer = partial.String()
	}
	return Result{Answer: strings.TrimSpace(answer)}, nil
}

type toolReceipt struct {
	call   tools.Call
	output tools.Output
}

type turnTools struct {
	turn       Turn
	calls      int
	receipts   map[string]toolReceipt
	panicValue any
}

type hostTool struct {
	spec tools.Spec
	host *turnTools
}

func (t hostTool) Spec() tools.Spec { return t.spec }

func (t hostTool) Handle(_ context.Context, call tools.Call) (output tools.Output, err error) {
	h := t.host
	if call.Custom || call.CallID == "" || h.turn.Execute == nil {
		return tools.Output{Output: "Инструмент недоступен для текущего запроса"}, nil
	}
	if prior, ok := h.receipts[call.CallID]; ok {
		if prior.call != call {
			return tools.Output{}, &tools.FatalError{Err: errors.New("model reused a call ID for different arguments")}
		}
		return prior.output, nil
	}
	if h.turn.MaxCalls > 0 && h.calls >= h.turn.MaxCalls {
		return tools.Output{}, &tools.FatalError{Err: ErrToolBudget}
	}
	h.calls++
	// The host rolls back its workflow transaction on panic. Preserve that
	// behavior across the registry's handler boundary.
	defer func() {
		if p := recover(); p != nil {
			h.panicValue = p
			err = &tools.FatalError{Err: fmt.Errorf("chat host tool %s failed", call.Name)}
		}
	}()
	result := h.turn.Execute(Call{ID: call.CallID, Tool: call.Name, Arguments: json.RawMessage(call.Arguments)})
	output = tools.Output{Output: result.Text, Success: result.Success}
	h.receipts[call.CallID] = toolReceipt{call: call, output: output}
	if result.Wait {
		err = &tools.FatalError{Err: errQueued}
	} else if result.Stop {
		err = &tools.FatalError{Err: ErrToolBudget}
	}
	return output, err
}
