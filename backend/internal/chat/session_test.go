package chat_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/chat"
)

func TestSessionUsesOnlyToolsForCurrentTurnAndRecordsResultsBeforeContinuing(t *testing.T) {
	session := chat.NewSession("chat-42")
	var recorded []chat.ToolResult
	var calls int
	lookup := chat.Tool{
		ToolSpec: chat.ToolSpec{Name: "lookup", InputSchema: map[string]any{"type": "object"}},
		Execute: func(_ context.Context, id string, call chat.ToolCall) (chat.ToolResult, error) {
			calls++
			if id != "chat-42" || call.ID != "first" || string(call.Arguments) != `{"key":"draft"}` {
				t.Fatalf("unexpected invocation in %q: %+v", id, call)
			}
			return chat.ToolResult{Content: "draft found", Metadata: `{"revision":2}`}, nil
		},
	}
	record := func(_ context.Context, id string, results []chat.ToolResult) error {
		if id != "chat-42" {
			t.Fatalf("unexpected result session %q", id)
		}
		recorded = append(recorded, results...)
		return nil
	}
	var rounds int
	err := session.Run(context.Background(), chat.Turn{
		Tools: []chat.Tool{lookup},
		Next: func(_ context.Context, id string, tools []chat.ToolSpec) (chat.Round, error) {
			rounds++
			if id != "chat-42" || len(tools) != 1 || tools[0].Name != "lookup" || tools[0].InputSchema["type"] != "object" {
				t.Fatalf("unexpected catalog for %q: %+v", id, tools)
			}
			if rounds == 1 {
				return chat.Round{ContinueAfterTools: true, ToolCalls: []chat.ToolCall{
					{ID: "first", Name: "lookup", Arguments: []byte(`{"key":"draft"}`)},
					{ID: "second", Name: "unavailable"},
				}}, nil
			}
			want := []chat.ToolResult{
				{CallID: "first", Content: "draft found", Metadata: `{"revision":2}`},
				{CallID: "second", Content: "Tool not found: unavailable", IsError: true},
			}
			if !slices.Equal(recorded, want) {
				t.Fatalf("model resumed with tool results %+v, want %+v", recorded, want)
			}
			return chat.Round{}, nil
		},
		RecordToolResults: record,
	})
	if err != nil || rounds != 2 || calls != 1 {
		t.Fatalf("first turn got %d rounds, %d calls, error %v", rounds, calls, err)
	}

	err = session.Run(context.Background(), chat.Turn{
		Next: func(_ context.Context, _ string, tools []chat.ToolSpec) (chat.Round, error) {
			if len(tools) != 0 {
				t.Fatalf("tools from the previous turn leaked: %+v", tools)
			}
			return chat.Round{ToolCalls: []chat.ToolCall{{ID: "third", Name: "lookup"}}}, nil
		},
		RecordToolResults: record,
	})
	if err != nil || calls != 1 || len(recorded) != 3 || recorded[2].CallID != "third" || !recorded[2].IsError {
		t.Fatalf("second turn got %d calls, results %+v, error %v", calls, recorded, err)
	}
}

func TestSessionPersistsResultsAndStopsAfterDenialOrCancellation(t *testing.T) {
	for _, stop := range []error{chat.ErrPermissionDenied, context.Canceled} {
		t.Run(stop.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var recorded []chat.ToolResult
			var rounds int
			err := chat.NewSession("chat-42").Run(ctx, chat.Turn{
				Tools: []chat.Tool{{
					ToolSpec: chat.ToolSpec{Name: "lookup"},
					Execute: func(_ context.Context, _ string, call chat.ToolCall) (chat.ToolResult, error) {
						if call.ID == "skipped" {
							t.Fatal("later tool executed after the turn stopped")
						}
						if stop == context.Canceled {
							cancel()
						}
						return chat.ToolResult{}, fmt.Errorf("tool stopped: %w", stop)
					},
				}},
				Next: func(_ context.Context, _ string, _ []chat.ToolSpec) (chat.Round, error) {
					rounds++
					return chat.Round{ContinueAfterTools: true, ToolCalls: []chat.ToolCall{
						{ID: "stopped", Name: "lookup"}, {ID: "skipped", Name: "lookup"},
					}}, nil
				},
				RecordToolResults: func(ctx context.Context, _ string, results []chat.ToolResult) error {
					if err := ctx.Err(); err != nil {
						t.Fatalf("result recorder received canceled context: %v", err)
					}
					recorded = results
					return nil
				},
			})
			if !errors.Is(err, stop) || rounds != 1 || len(recorded) != 2 || recorded[0].CallID != "stopped" || recorded[1].CallID != "skipped" || !recorded[0].IsError || !recorded[1].IsError {
				t.Fatalf("got %d rounds, results %+v, error %v, want %v", rounds, recorded, err, stop)
			}
		})
	}
}

func TestSessionRejectsOverlappingTurns(t *testing.T) {
	session := chat.NewSession("chat-42")
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	turn := chat.Turn{
		Next: func(_ context.Context, _ string, _ []chat.ToolSpec) (chat.Round, error) {
			close(started)
			<-release
			return chat.Round{}, nil
		},
		RecordToolResults: func(context.Context, string, []chat.ToolResult) error { return nil },
	}
	go func() { done <- session.Run(context.Background(), turn) }()
	<-started
	err := session.Run(context.Background(), turn)
	close(release)
	if !errors.Is(err, chat.ErrSessionBusy) {
		t.Errorf("overlapping run got %v, want %v", err, chat.ErrSessionBusy)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
