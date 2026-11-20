package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
	"github.com/mumg/ai_secretary/backend/internal/chatharness/prompt"
)

// Compact runs a context-checkpoint compaction (codex's compact task,
// prompts/templates/compact/prompt.md): the model summarizes the
// conversation under the compaction instructions and the history is replaced
// by the AGENTS.md item (kept, when present) plus the wrapped summary. Run
// it between turns — it refuses while a turn is active.
func (s *Session) Compact(ctx context.Context) (string, error) {
	s.mu.Lock()
	active := s.active
	turn := s.turnSeq.Load()
	s.mu.Unlock()
	if active != nil {
		return "", fmt.Errorf("agent: cannot compact while a turn is active (interrupt first)")
	}

	s.historyMu.Lock()
	hist := append([]llm.Item(nil), s.history...)
	revision := s.historyRevision
	s.historyMu.Unlock()

	var keep []llm.Item
	if len(hist) > 0 && isAgentsItem(hist[0]) {
		keep = append(keep, hist[0])
	}

	summary, err := s.summarize(ctx, hist)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if s.active != nil || s.turnSeq.Load() != turn || s.historyRevision != revision {
		return "", fmt.Errorf("agent: conversation changed during compaction")
	}
	s.history = append(keep, llm.NewUserMessage(prompt.SummaryPrefix()+summary))
	s.historyRevision++
	return summary, nil
}

// summarize performs the one-shot compaction model call.
func (s *Session) summarize(ctx context.Context, hist []llm.Item) (string, error) {
	req := llm.BuildRequest(s.cfg.Model, prompt.CompactPrompt(), hist, nil, nil)
	sr, err := s.client.Stream(ctx, &req)
	if err != nil {
		return "", err
	}
	defer sr.Close()

	var summary string
	for {
		ev, err := sr.Next(ctx)
		if err != nil {
			return "", err
		}
		switch e := ev.(type) {
		case llm.ItemDone:
			if e.Item.Type == llm.ItemMessage {
				summary = e.Item.TextContent()
			}
		case llm.Completed:
			if e.Incomplete || strings.TrimSpace(summary) == "" {
				return "", fmt.Errorf("agent: compaction returned no complete summary")
			}
			return summary, nil
		case llm.Failed:
			return "", &llm.APIError{Code: e.Code, Message: e.Message, Retryable: e.Retryable}
		}
	}
}

// isAgentsItem recognizes the AGENTS.md carrier by its marker so Compact can
// preserve it.
func isAgentsItem(it llm.Item) bool {
	return it.Type == llm.ItemMessage && it.Role == "user" &&
		strings.HasPrefix(it.TextContent(), prompt.AgentsMarker)
}
