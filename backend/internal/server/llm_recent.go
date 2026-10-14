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

func (s *Server) startLLMRecent(schema, purpose string, user any, retryKind string, retryID any) int64 {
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
	if err := s.Pool.QueryRow(ctx, `INSERT INTO llm_recent_requests(request_type,subject,phase,retry_kind,retry_id)
 VALUES($1,$2,'waiting',$3,$4) RETURNING id`, requestType, llmSubject(user), retryKind, retryID).Scan(&id); err != nil {
		slog.Warn("LLM recent request could not be started")
	}
	return id
}

func (s *Server) setLLMRecentRunning(id int64) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET phase='running' WHERE id=$1`, id); err != nil {
		slog.Warn("LLM recent request phase could not be saved")
	}
}

func (s *Server) annotateLLMRecent(id int64, cfg M) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	connection := str(cfg, "connection_id")
	if connection == "" {
		connection = "default"
	}
	step := int(num(cfg, "cascade_step"))
	if step < 1 {
		step = 1
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET connection_id=$2,model=$3,cascade_step=$4 WHERE id=$1`, id, connection, str(cfg, "model"), step); err != nil {
		slog.Warn("LLM attempt metadata could not be saved")
	}
}

func (s *Server) finishLLMRecent(id int64, m llmMeasurement, outcome string) {
	if id == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := s.Pool.Exec(ctx, `UPDATE llm_recent_requests SET finished_at=now(),outcome=$2,
 duration_ms=$3,input_bytes=$4,output_bytes=$5 WHERE id=$1`, id, outcome,
		float64(time.Since(m.started).Microseconds())/1000, m.inputBytes, m.outputBytes)
	if err != nil {
		slog.Warn("LLM recent request could not be finished")
	}
	_, _ = s.Pool.Exec(ctx, `DELETE FROM llm_recent_requests WHERE started_at < now()-interval '30 days'`)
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

func (q *request) llmRecent() []M {
	return q.rows(`SELECT id,started_at,finished_at,request_type,subject,phase,connection_id,model,cascade_step,
 CASE WHEN outcome='pending' AND started_at < now()-interval '1 hour' THEN 'interrupted' ELSE outcome END AS outcome,
 CASE WHEN outcome='pending' AND started_at >= now()-interval '1 hour'
 THEN EXTRACT(EPOCH FROM (now()-started_at))*1000 ELSE duration_ms END AS duration_ms,
 input_bytes,output_bytes,
 CASE WHEN outcome='timeout' AND retry_kind='event' THEN EXISTS(
   SELECT 1 FROM communication_events e WHERE e.id=retry_id AND e.analysis_state IN ('PENDING','FAILED'))
 WHEN outcome='timeout' AND retry_kind='task_extraction' THEN EXISTS(
   SELECT 1 FROM communication_events e WHERE e.id=retry_id AND e.analysis_state='COMPLETED'
   AND e.analysis_result::jsonb->'task_extraction'->>'status'='PENDING')
 WHEN outcome='timeout' AND retry_kind='thread_topics' THEN EXISTS(
   SELECT 1 FROM conversation_threads t WHERE t.id=retry_id AND t.topic_summary_status IN ('PENDING','FAILED'))
 ELSE false END AS retryable
 FROM llm_recent_requests
 ORDER BY CASE WHEN outcome='pending' AND started_at >= now()-interval '1 hour' THEN 0 ELSE 1 END,
 started_at DESC,id DESC LIMIT 10`)
}

func (q *request) retryTimedOutLLM(id int64) M {
	row := q.one("SELECT retry_kind,retry_id,outcome FROM llm_recent_requests WHERE id=$1 FOR UPDATE", id)
	if str(row, "outcome") != "timeout" || row["retry_id"] == nil {
		fail(409, "This LLM request cannot be retried")
	}
	update := func(sql string, args ...any) bool {
		tag, err := q.db.Exec(q.Context, sql, args...)
		check(err)
		return tag.RowsAffected() > 0
	}
	var queued bool
	switch str(row, "retry_kind") {
	case "event":
		queued = update(`UPDATE communication_events SET analysis_state='PENDING',analysis_attempts=0,
			analysis_error=NULL,next_analysis_at=NULL,updated_at=now() WHERE id=$1
			AND analysis_state IN ('PENDING','FAILED')`, row["retry_id"])
	case "task_extraction":
		queued = update(`UPDATE communication_events SET analysis_result=jsonb_set(
			analysis_result::jsonb,'{task_extraction}',
			(analysis_result::jsonb->'task_extraction') - 'next_at' - 'error' || '{"attempts":0}'::jsonb),updated_at=now()
			WHERE id=$1 AND analysis_state='COMPLETED'
			AND analysis_result::jsonb->'task_extraction'->>'status'='PENDING'`, row["retry_id"])
	case "thread_topics":
		queued = update(`UPDATE conversation_threads SET topic_summary_status='PENDING',
			topic_summary_retry_at=NULL,topic_summary_attempts=0,topic_summary_error=NULL,updated_at=now()
			WHERE id=$1 AND topic_summary_status IN ('PENDING','FAILED')`, row["retry_id"])
	default:
		fail(409, "This LLM request cannot be retried")
	}
	return M{"queued": queued}
}
