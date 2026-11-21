// chat-harness-probe verifies the production adapter with a local Responses
// fixture. It uses neither credentials nor a Secretary database.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/chatharness"
)

const (
	contextText = "Контекст тестового проекта: Речной"
	toolName    = "search_knowledge"
	callID      = "call_probe"
	answer      = "В тестовом каталоге найден речной причал."
)

type object = map[string]any

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("OK: context, host calls, streamed answer and handoff to the execution queue")
}

func run() error {
	provider := httptest.NewServer(http.HandlerFunc(serveResponses))
	defer provider.Close()
	engine := chatharness.New(chatharness.Config{BaseURL: provider.URL + "/v1", Model: "probe-model"})
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	for _, wait := range []bool{false, false, true, false} {
		called := false
		progress := ""
		turn, err := engine.Run(ctx, chatharness.Turn{
			Text: "Найди причал", Instructions: "Use the host for project knowledge.",
			Context: map[string]string{"project": contextText},
			Tools: []chatharness.Tool{{Name: toolName, Description: "Search the current project", InputSchema: object{
				"type": "object", "required": []string{"query"}, "additionalProperties": false,
				"properties": object{"query": object{"type": "string"}},
			}}},
			Execute: func(call chatharness.Call) chatharness.ToolResult {
				var args struct{ Query string }
				called = !called && call.ID == callID && call.Tool == toolName &&
					json.Unmarshal(call.Arguments, &args) == nil && args.Query == "причал"
				return chatharness.ToolResult{Text: "fixture-source-1: речной причал", Success: called, Wait: wait}
			},
			Progress: func(text string) { progress = text },
		})
		if err != nil {
			return err
		}
		if !called || turn.Waiting != wait || wait && (turn.Answer != "" || progress != "") ||
			!wait && (turn.Answer != answer || progress != answer) {
			return fmt.Errorf("unexpected outcome: called=%t, waiting=%t, answer=%q, stream=%q", called, turn.Waiting, turn.Answer, progress)
		}
	}
	return nil
}

func serveResponses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/responses" {
		http.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "cannot read provider request", http.StatusBadRequest)
		return
	}
	var request struct {
		Input []json.RawMessage
		Tools []struct{ Type, Name string }
	}
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	hasTool := false
	for _, tool := range request.Tools {
		switch tool.Type {
		case "shell", "local_shell", "web_search", "web_search_preview":
			http.Error(w, "unexpected built-in tool: "+tool.Type, http.StatusBadRequest)
			return
		}
		switch tool.Name {
		case "exec_command", "write_stdin", "apply_patch", "shell", "shell_command":
			http.Error(w, "unexpected built-in tool: "+tool.Name, http.StatusBadRequest)
			return
		}
		hasTool = hasTool || tool.Name == toolName
	}
	if !hasTool {
		http.Error(w, "host tool missing", http.StatusBadRequest)
		return
	}
	var toolResult bool
	for _, raw := range request.Input {
		var item struct {
			Type   string
			CallID string `json:"call_id"`
			Output json.RawMessage
		}
		if json.Unmarshal(raw, &item) == nil && item.Type == "function_call_output" &&
			item.CallID == callID && bytes.Contains(item.Output, []byte("fixture-source-1")) {
			toolResult = true
			break
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	event := func(fields object) {
		data, _ := json.Marshal(fields)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", fields["type"], data)
	}
	if toolResult {
		event(object{"type": "response.created", "response": object{"id": "probe-2"}})
		message := object{"type": "message", "role": "assistant", "id": "probe-message",
			"content": []object{{"type": "output_text", "text": answer}}}
		event(object{"type": "response.output_item.added", "item": message})
		event(object{"type": "response.output_text.delta", "delta": answer})
		event(object{"type": "response.output_item.done", "item": message})
		event(object{"type": "response.completed", "response": object{"id": "probe-2"}})
		return
	}
	if !bytes.Contains(body, []byte(contextText)) {
		http.Error(w, "context missing in provider request", http.StatusBadRequest)
		return
	}
	event(object{"type": "response.created", "response": object{"id": "probe-1"}})
	event(object{"type": "response.output_item.done", "item": object{
		"type": "function_call", "name": toolName, "call_id": callID, "arguments": `{"query":"причал"}`,
	}})
	event(object{"type": "response.completed", "response": object{"id": "probe-1"}})
}
