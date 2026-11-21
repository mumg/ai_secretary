package server

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestChatDiscoveryContinuesWithoutWaitingForChildLease(t *testing.T) {
	s := testServer(t)
	const startTimeout = 20 * time.Second
	const continuationTimeout = 20 * time.Second
	requested, continued := make(chan struct{}), make(chan struct{})
	var first, second sync.Once
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			first.Do(func() { close(requested) })
			return M{"action": "call", "tool_id": "core.application.capabilities", "arguments": M{"section": "plugins", "limit": 20}}
		}
		second.Do(func() { close(continued) })
		return M{"action": "answer", "answer": "Synthetic discovery completed"}
	})
	call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Describe the synthetic application capabilities"}, 202)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	if !s.processChatQueued(ctx) {
		t.Fatal("chat was not queued")
	}
	done := make(chan struct{})
	go func() { defer close(done); s.workflowExecutor(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case <-requested:
	case <-time.After(startTimeout):
		t.Fatal("model did not select discovery")
	}
	select {
	case <-continued:
	case <-time.After(continuationTimeout):
		t.Fatal("discovery continuation waited for the 30-second child lease")
	}
}
