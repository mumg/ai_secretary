package server

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type workflowQueueKey struct{}
type workflowQueue string

const (
	chatWorkflowQueue       workflowQueue = "chat"
	backgroundWorkflowQueue workflowQueue = "background"
)

func withWorkflowQueue(ctx context.Context, lane workflowQueue) context.Context {
	return context.WithValue(ctx, workflowQueueKey{}, lane)
}

// The fragments are server-owned constants, never caller input.
func workflowQueuePredicate(ctx context.Context, alias string) string {
	switch ctx.Value(workflowQueueKey{}) {
	case chatWorkflowQueue:
		return alias + ".object_type='chat'"
	case backgroundWorkflowQueue:
		return alias + ".object_type<>'chat'"
	default:
		return "true"
	}
}

func (s *Server) newChatProcessor(ctx context.Context) (*Server, error) {
	config := s.Pool.Config().Copy()
	config.MaxConns, config.MinConns = 12, 0
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	chat := New(pool, s.Config, s.Version)
	chat.chatProcessor = true
	chat.SystemDiagnosticAccess = s.SystemDiagnosticAccess
	chat.SystemDiagnosticAllowed = s.SystemDiagnosticAllowed
	return chat, nil
}

func (s *Server) processChatQueued(ctx context.Context) bool {
	return s.processChat(withWorkflowQueue(ctx, chatWorkflowQueue))
}

func (s *Server) processChatMaintenance(ctx context.Context) bool {
	if s.processChatCompaction(ctx) {
		return true
	}
	return s.processChatContextIndex(ctx)
}
