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

func (s *Server) startLLMRecent(schema, purpose string, user any) int64 {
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
	if err := s.Pool.QueryRow(ctx, `INSERT INTO llm_recent_requests(request_type,subject,phase)
 VALUES($1,$2,'waiting') RETURNING id`, requestType, llmSubject(user)).Scan(&id); err != nil {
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
	return q.rows(`SELECT id,started_at,finished_at,request_type,subject,phase,
 CASE WHEN outcome='pending' AND started_at < now()-interval '1 hour' THEN 'interrupted' ELSE outcome END AS outcome,
 CASE WHEN outcome='pending' AND started_at >= now()-interval '1 hour'
 THEN EXTRACT(EPOCH FROM (now()-started_at))*1000 ELSE duration_ms END AS duration_ms,
 input_bytes,output_bytes FROM llm_recent_requests
 ORDER BY CASE WHEN outcome='pending' AND started_at >= now()-interval '1 hour' THEN 0 ELSE 1 END,
 started_at DESC,id DESC LIMIT 10`)
}
