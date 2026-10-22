package server

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

type llmMeasurement struct {
	llmTokenCount
	started                               time.Time
	wait                                  time.Duration
	inputBytes, outputBytes, httpRequests int
}

func (m llmMeasurement) duration() time.Duration {
	if m.started.IsZero() {
		return 0
	}
	return time.Since(m.started)
}

func llmOutcome(err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var failure *llmFailure
	if errors.As(err, &failure) {
		if failure.providerError {
			return "provider_error"
		}
		if failure.contextLimit {
			return "context_limit"
		}
		if failure.tokenLimit {
			return "token_limit"
		}
		if strings.Contains(failure.message, "504") || strings.Contains(failure.message, "время ожидания") {
			return "timeout"
		}
		if strings.Contains(failure.message, "HTTP") {
			return "http_error"
		}
		if strings.Contains(failure.message, "соединения") {
			return "connection_error"
		}
	}
	return "invalid_response"
}

// Persist independently of the analysis transaction, including failed/cancelled
// work. Store only counters: never prompts, replies, URLs or credentials.
func (s *Server) recordLLMMetric(cfg M, schema string, m llmMeasurement, outcome string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `INSERT INTO llm_metrics
 (hour,provider,model,request_type,outcome,attempts,duration_ms,wait_ms,input_bytes,output_bytes,http_requests)
 VALUES(date_trunc('hour',now()),$1,$2,$3,$4,1,$5,$6,$7,$8,$9)
 ON CONFLICT(hour,provider,model,request_type,outcome) DO UPDATE SET
 attempts=llm_metrics.attempts+1,duration_ms=llm_metrics.duration_ms+EXCLUDED.duration_ms,
 wait_ms=llm_metrics.wait_ms+EXCLUDED.wait_ms,input_bytes=llm_metrics.input_bytes+EXCLUDED.input_bytes,
 output_bytes=llm_metrics.output_bytes+EXCLUDED.output_bytes,http_requests=llm_metrics.http_requests+EXCLUDED.http_requests`,
		str(cfg, "provider"), str(cfg, "model"), schema, outcome, float64(m.duration().Microseconds())/1000,
		float64(m.wait.Microseconds())/1000, m.inputBytes, m.outputBytes, m.httpRequests)
	if err != nil {
		slog.Warn("LLM metrics could not be saved")
		return
	}
	// Hourly aggregates are small and indexed by time; keep a rolling month.
	_, _ = s.Pool.Exec(ctx, "DELETE FROM llm_metrics WHERE hour < now()-interval '30 days'")
}

func (q *request) llmMetrics() M {
	// Current partial hour plus 23 preceding hours; use identical boundaries for
	// every aggregation, also when a status request spans an hour boundary.
	since := time.Now().UTC().Truncate(time.Hour).Add(-23 * time.Hour)
	rows := q.rows(`SELECT hour,provider,model,request_type,outcome,attempts,duration_ms,wait_ms,input_bytes,output_bytes,http_requests
 FROM llm_metrics WHERE hour >= $1 ORDER BY hour,provider,model,request_type,outcome`, since)
	return M{"since": since, "hours": 24, "rows": rows}
}
