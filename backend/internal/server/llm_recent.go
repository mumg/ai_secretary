package server

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// Only metadata needed by Status is persisted. Prompts and model replies stay out
// of this table. Some calls have no message subject, in which case it is empty.
func llmSubject(user any) string {
	find := func(value any) string {
		var fields map[string]any
		switch v := value.(type) {
		case M:
			fields = v
		case map[string]any:
			fields = v
		}
		for _, key := range []string{"subject", "meeting_title", "title"} {
			if raw, ok := fields[key].(string); ok {
				return raw
			}
		}
		return ""
	}
	subject := find(user)
	if subject == "" {
		switch values := user.(type) {
		case []M:
			for i := len(values) - 1; i >= 0 && subject == ""; i-- {
				subject = find(values[i])
			}
		case []any:
			for i := len(values) - 1; i >= 0 && subject == ""; i-- {
				subject = find(values[i])
			}
		}
	}
	subject = strings.TrimSpace(subject)
	runes := []rune(subject)
	if len(runes) > 200 {
		subject = string(runes[:200])
	}
	return subject
}

func (s *Server) startLLMRecent(schema, purpose string, user any, retryKind string, retryID any, priorities ...int) int64 {
	priority := 0
	if len(priorities) > 0 {
		priority = priorities[0]
	}
	return s.startLLMRecentOnQueue(schema, purpose, user, retryKind, retryID, priority, "")
}

func (s *Server) startLLMRecentOnQueue(schema, purpose string, user any, retryKind string, retryID any, priority int, queue string) int64 {
	requestType := purpose
	if requestType == "" {
		requestType = schema
	}
	if requestType == "" {
		requestType = "freeform"
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var id int64
	if err := s.Pool.QueryRow(ctx, `INSERT INTO llm_recent_requests(request_type,subject,phase,retry_kind,retry_id,lease_until,connection_id,priority,queue_key)
 VALUES($1,$2,'waiting',$3,$4,now()+interval '45 seconds','',$5,$6) RETURNING id`, requestType, llmSubject(user), retryKind, retryID, priority, queue).Scan(&id); err != nil {
		slog.Warn("LLM recent request could not be started")
	}
	if id != 0 {
		s.recentActive.Store(id, struct{}{})
	}
	return id
}

func (s *Server) setLLMRecentRunning(id int64, wait time.Duration) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET phase='running',running_at=now(),wait_ms=$2 WHERE id=$1`, id, float64(wait.Microseconds())/1000); err != nil {
		slog.Warn("LLM recent request phase could not be saved")
	}
}

func (s *Server) annotateLLMRecent(id int64, cfg M) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection := telemetryConnectionID(cfg)
	if connection == "" {
		connection = "default"
	}
	step := 1 // Historical telemetry column; new requests have one model.
	if step < 1 {
		step = 1
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET connection_id=$2,model=$3,cascade_step=$4,provider=$5,queue_key=$2 WHERE id=$1`, id, connection, str(cfg, "model"), step, str(cfg, "provider")); err != nil {
		slog.Warn("LLM attempt metadata could not be saved")
	}
}

func (s *Server) finishLLMRecent(id int64, m llmMeasurement, outcome string) {
	defer s.recentActive.Delete(id)
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	generation, generationEstimated := m.generationTiming()
	_, err := s.Pool.Exec(ctx, `WITH finished AS (UPDATE llm_recent_requests SET finished_at=now(),outcome=$2,
 duration_ms=$3,wait_ms=$4,input_bytes=$5,output_bytes=$6,input_tokens=$7,output_tokens=$8,input_tokens_estimated=$9,output_tokens_estimated=$10,generation_ms=$11,generation_ms_estimated=$12 WHERE id=$1
 RETURNING priority,queue_key,running_at)
 INSERT INTO llm_chat_priority(connection_id,blocked_until)
 SELECT queue_key,clock_timestamp()+$13::int*interval '1 second' FROM finished WHERE priority>=100 AND running_at IS NOT NULL AND queue_key<>''
 ON CONFLICT(connection_id) DO UPDATE SET blocked_until=greatest(llm_chat_priority.blocked_until,excluded.blocked_until)`, id, outcome,
		float64(m.duration().Microseconds())/1000, float64(m.wait.Microseconds())/1000, m.inputBytes, m.outputBytes, m.inputTokens, m.outputTokens, m.inputTokensEstimated, m.outputTokensEstimated, generation, generationEstimated, chatPriorityPenaltySeconds)
	if err != nil {
		slog.Warn("LLM recent request could not be finished")
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM llm_recent_requests WHERE started_at < now()-interval '90 days'`)
}

// The stream reader sends immutable snapshots to one bounded worker. Database
// latency never stalls token reception; the latest pending snapshot replaces
// older ones. The timer also flushes a last fragment when the stream goes quiet.
func (s *Server) liveLLMRecentTokens(id int64) (func(*llmTokenCount), func()) {
	if id == 0 {
		return func(*llmTokenCount) {}, func() {}
	}
	type snapshot struct {
		input, output                   *int64
		inputEstimated, outputEstimated bool
		text                            string
		generation                      *float64
		generationEstimated             bool
	}
	updates := make(chan snapshot, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var latest snapshot
		dirty, first, outputStarted := false, true, false
		flush := func() {
			if !dirty {
				return
			}
			tokens := llmTokenCount{inputTokens: latest.input, outputTokens: latest.output, inputTokensEstimated: latest.inputEstimated, outputTokensEstimated: latest.outputEstimated}
			if latest.outputEstimated {
				n := int64(genericTokenCount(latest.text))
				tokens.outputTokens = &n
			}
			tokens.generationMS = latest.generation
			s.updateLLMRecentProgress(id, &tokens, latest.generationEstimated)
			dirty, first, outputStarted = false, false, len(latest.text) > 0
		}
		for {
			select {
			case value, ok := <-updates:
				if !ok {
					flush()
					return
				}
				latest = value
				dirty = true
				if first || !outputStarted && len(latest.text) > 0 {
					flush()
				}
			case <-ticker.C:
				flush()
			}
		}
	}()
	publish := func(tokens *llmTokenCount) {
		// Builder.String returns an immutable prefix; subsequent appends do not
		// mutate its bytes. Provider counters are replaced, never modified in place.
		generation, estimated := tokens.generationTiming()
		value := snapshot{tokens.inputTokens, tokens.outputTokens, tokens.inputTokensEstimated, tokens.outputTokensEstimated, tokens.generated.String(), generation, estimated}
		select {
		case updates <- value:
		default:
			select {
			case <-updates:
			default:
			}
			updates <- value
		}
	}
	return publish, func() { close(updates); <-done }
}

// Publish counters independently of the processing transaction. Only active
// attempts can be updated; a late progress write cannot replace final usage.
func (s *Server) updateLLMRecentTokens(id int64, tokens *llmTokenCount) {
	_, estimated := tokens.generationTiming()
	s.updateLLMRecentProgress(id, tokens, estimated)
}

func (s *Server) updateLLMRecentProgress(id int64, tokens *llmTokenCount, generationEstimated bool) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	generation, _ := tokens.generationTiming()
	_, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET input_tokens=$2,output_tokens=$3,input_tokens_estimated=$4,output_tokens_estimated=$5,generation_ms=$6,generation_ms_estimated=$7 WHERE id=$1 AND outcome='pending'`, id, tokens.inputTokens, tokens.outputTokens, tokens.inputTokensEstimated, tokens.outputTokensEstimated, generation, generationEstimated)
	if err != nil {
		slog.Warn("LLM live token counters could not be saved")
	}
}

func (s *Server) setLLMRecentInputBytes(id int64, inputBytes int) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET input_bytes=$2 WHERE id=$1`, id, inputBytes); err != nil {
		slog.Warn("LLM recent request input size could not be saved")
	}
}

// A process renews only requests still present in its own active set. API and
// worker lifetimes are independent; a restarted process cannot revive old IDs.
func (s *Server) refreshLLMRecentLease(expire bool) {
	ids := []int64{}
	s.recentActive.Range(func(key, value any) bool { ids = append(ids, key.(int64)); return true })
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET lease_until=now()+CASE WHEN $2 THEN interval '0 seconds' ELSE interval '45 seconds' END WHERE id=ANY($1) AND outcome='pending'`, ids, expire)
	if err != nil {
		slog.Warn("LLM request liveness could not be saved")
	}
}

func (s *Server) maintainLLMRecent(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	defer s.refreshLLMRecentLease(true)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refreshLLMRecentLease(false)
		}
	}
}

func (q *request) llmRecent() []M {
	return q.rows(`WITH recent AS (
 SELECT *, outcome='pending' AND COALESCE(lease_until,started_at+interval '1 hour')<now() AS interrupted
 FROM llm_recent_requests
 ) SELECT id,started_at,
 CASE WHEN interrupted THEN COALESCE(lease_until,started_at+interval '1 hour') ELSE finished_at END AS finished_at,
 request_type,subject,phase,connection_id,provider,model,cascade_step,
 input_tokens,output_tokens,input_tokens_estimated,output_tokens_estimated,generation_ms,generation_ms_estimated,
 COALESCE((SELECT label FROM llm_connections c WHERE c.id=recent.connection_id),connection_id) AS connection_label,
 CASE WHEN interrupted THEN 'interrupted' ELSE outcome END AS outcome,
 CASE WHEN outcome='pending' AND phase='running'
 THEN GREATEST(0,EXTRACT(EPOCH FROM (
 CASE WHEN interrupted THEN COALESCE(lease_until,started_at+interval '1 hour') ELSE now() END
 -COALESCE(running_at,started_at)))*1000)
 WHEN outcome='pending' AND phase='waiting' THEN 0 ELSE duration_ms END AS duration_ms,
 wait_ms,input_bytes,output_bytes,
 EXISTS(SELECT 1 FROM llm_error_exchanges e WHERE e.request_id=recent.id) AS has_error_exchange,
 EXISTS(SELECT 1 FROM llm_error_exchanges e WHERE e.request_id=recent.id AND e.outcome='tool_call_rejected') AS has_tool_rejection,
 ` + analysisRetryEligibilitySQL() + ` AS retryable
 FROM recent
 ORDER BY CASE WHEN outcome='pending' AND NOT interrupted THEN 0 ELSE 1 END,
 started_at DESC,id DESC LIMIT 10`)
}

func (q *request) retryTimedOutLLM(id int64) M {
	row := q.one("SELECT retry_kind,retry_id,outcome FROM llm_recent_requests WHERE id=$1 FOR UPDATE", id)
	if str(row, "outcome") != "timeout" || row["retry_id"] == nil {
		fail(409, "This LLM request cannot be retried")
	}
	for _, rule := range analysisRetryRules {
		if string(rule.Kind) == str(row, "retry_kind") {
			tag, err := q.db.Exec(q.Context, rule.updateSQL(), row["retry_id"])
			check(err)
			return M{"queued": tag.RowsAffected() > 0}
		}
	}
	fail(409, "This LLM request cannot be retried")
	return nil
}
