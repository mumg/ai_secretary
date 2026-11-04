package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestChatPriorityPenaltyBlocksBackgroundWithFreeProviderSlot(t *testing.T) {
	s := testServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		writeJSON(w, 200, M{"message": M{"content": "Synthetic answer"}, "done": true})
	}))
	t.Cleanup(provider.Close)
	t.Cleanup(func() { cancel(); finish() })
	connection := routingConnection(t, s, "Synthetic penalty provider", "ollama", provider.URL, "synthetic-penalty", "", M{})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"max_parallel_requests": 2}}}, 200)
	call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(connection, "id")+"/default", nil, 200)
	chat := startQueuedAnalysis(s, ctx, "chat_intent")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("chat did not acquire a model slot")
	}
	// A long running chat must remain protected even beyond the saved deadline.
	_, err := s.Pool.Exec(ctx, `UPDATE llm_chat_priority SET blocked_until=clock_timestamp()-interval '1 second'`)
	check(err)
	background := startQueuedAnalysis(New(s.Pool, s.Config, s.Version), ctx, "message_analysis")
	select {
	case <-started:
		t.Fatal("background reached the LLM while the user was active in chat, despite the required penalty")
	case <-time.After(200 * time.Millisecond):
	}
	// Finish the chat, but keep the background waiting through its grace window.
	finish()
	queuedResult(t, ctx, chat, "synthetic-penalty")
	select {
	case <-started:
		t.Fatal("background interrupted the 30-second chat grace window")
	case <-time.After(100 * time.Millisecond):
	}
	var remaining float64
	check(s.Pool.QueryRow(ctx, `SELECT extract(epoch FROM blocked_until-clock_timestamp()) FROM llm_chat_priority WHERE connection_id=$1`, str(connection, "id")).Scan(&remaining))
	if remaining < 28 || remaining > 31 {
		t.Fatal("chat did not renew a 30-second penalty at completion", remaining)
	}
	_, err = s.Pool.Exec(ctx, `UPDATE llm_chat_priority SET blocked_until=clock_timestamp()+interval '5 seconds'`)
	check(err)
	next := startQueuedAnalysis(s, ctx, "chat_intent")
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the penalty incorrectly delayed another chat message")
	}
	queuedResult(t, ctx, next, "synthetic-penalty")
	check(s.Pool.QueryRow(ctx, `SELECT extract(epoch FROM blocked_until-clock_timestamp()) FROM llm_chat_priority WHERE connection_id=$1`, str(connection, "id")).Scan(&remaining))
	if remaining < 28 || remaining > 31 {
		t.Fatal("active chat did not move the deadline forward", remaining)
	}
	_, err = s.Pool.Exec(ctx, `UPDATE llm_chat_priority SET blocked_until=clock_timestamp()-interval '1 second'`)
	check(err)
	queuedResult(t, ctx, background, "synthetic-penalty")
}
