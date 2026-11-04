package server

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

// Nullable counters distinguish an unknown measurement from zero consumption.
// Provider counts replace estimates (including an explicit zero), never add to
// them: streamed usage frames are cumulative and may be repeated.
type llmTokenCount struct {
	inputTokens, outputTokens                   *int64
	inputTokensEstimated, outputTokensEstimated bool
	generated                                   strings.Builder
	generationFirst, generationLast             time.Time
	generationMS                                *float64
}

func tokenNumber(value any) *int64 {
	n, ok := value.(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1<<53 || n != math.Trunc(n) {
		return nil
	}
	result := int64(n)
	return &result
}

func (m *llmTokenCount) begin(messages []M, schema json.RawMessage) {
	encoded, _ := json.Marshal(messages)
	n := int64(genericTokenCount(string(encoded)) + genericTokenCount(string(schema)))
	m.inputTokens = &n
	m.inputTokensEstimated = true
	output := int64(0)
	m.outputTokens = &output
	m.outputTokensEstimated = true
}

func (m *llmTokenCount) observe(result M) {
	input, output := tokenNumber(result["prompt_eval_count"]), tokenNumber(result["eval_count"])
	if usage := obj(result, "usage"); usage != nil {
		if n := tokenNumber(usage["prompt_tokens"]); n != nil {
			input = n
		}
		if n := tokenNumber(usage["completion_tokens"]); n != nil {
			output = n
		}
	}
	if input != nil {
		m.inputTokens = input
		m.inputTokensEstimated = false
	}
	if output != nil {
		m.outputTokens = output
		m.outputTokensEstimated = false
	}
	// Ollama reports nanoseconds spent decoding, excluding prompt evaluation.
	if duration, ok := result["eval_duration"].(float64); ok && duration > 0 && !math.IsInf(duration, 0) && !math.IsNaN(duration) {
		ms := duration / 1e6
		m.generationMS = &ms
	} else if duration, ok := obj(result, "timings")["predicted_ms"].(float64); ok && duration > 0 && !math.IsInf(duration, 0) && !math.IsNaN(duration) {
		m.generationMS = &duration
	}
}

func (m *llmTokenCount) generationChunk(at time.Time) {
	if m.generationFirst.IsZero() {
		m.generationFirst = at
	}
	m.generationLast = at
}

func (m *llmTokenCount) generationTiming() (*float64, bool) {
	if m.generationMS != nil {
		return m.generationMS, false
	}
	if !m.generationFirst.IsZero() && m.generationLast.After(m.generationFirst) {
		ms := float64(m.generationLast.Sub(m.generationFirst).Microseconds()) / 1000
		if ms > 0 {
			return &ms, true
		}
	}
	return nil, false
}

func (m *llmTokenCount) snapshot() {
	if m.outputTokensEstimated {
		n := int64(genericTokenCount(m.generated.String()))
		m.outputTokens = &n
	}
}

func (m *llmTokenCount) finish() {
	m.snapshot()
	m.generated.Reset()
}

func telemetryConnectionID(cfg M) string {
	if id := str(cfg, "telemetry_connection_id"); id != "" {
		return id
	}
	if id := str(cfg, "connection_id"); id != "" {
		return id
	}
	return "default"
}

// Aggregate persisted attempt records at exact time boundaries. Errors and
// retries count independently; old records without usage remain visible as
// missing coverage rather than being fabricated from byte sizes.
func (q *request) llmTokenUsage() M {
	now := time.Now().UTC()
	rows := q.rows(`WITH periods(id,since) AS (VALUES
 ('day',$1::timestamptz-interval '24 hours'),
 ('week',$1::timestamptz-interval '7 days'),
 ('month',$1::timestamptz-interval '30 days'))
 SELECT p.id AS period,p.since,
 CASE WHEN GROUPING(r.request_type)=0 THEN 'request_type'
      WHEN GROUPING(r.connection_id)=0 THEN 'connection' ELSE 'total' END AS dimension,
 r.request_type,r.connection_id,
 CASE WHEN GROUPING(r.connection_id)=0 THEN max(COALESCE(c.label,r.connection_id)) END AS connection_label,
 count(r.id) AS requests,
 count(r.id) FILTER(WHERE r.input_tokens IS NOT NULL AND r.output_tokens IS NOT NULL) AS counted_requests,
 count(r.id) FILTER(WHERE r.input_tokens_estimated OR r.output_tokens_estimated) AS estimated_requests,
 count(r.id) FILTER(WHERE r.input_tokens_estimated) AS input_estimated_requests,
 count(r.id) FILTER(WHERE r.output_tokens_estimated) AS output_estimated_requests,
 COALESCE(sum(r.input_tokens),0)::bigint AS input_tokens,
 COALESCE(sum(r.output_tokens),0)::bigint AS output_tokens,
 COALESCE(sum(r.input_tokens) FILTER(WHERE r.input_tokens_estimated),0)::bigint AS estimated_input_tokens,
 COALESCE(sum(r.output_tokens) FILTER(WHERE r.output_tokens_estimated),0)::bigint AS estimated_output_tokens
 FROM periods p LEFT JOIN llm_recent_requests r ON r.finished_at>=p.since
 AND r.finished_at<=$1 AND r.outcome<>'pending'
 LEFT JOIN llm_connections c ON c.id=r.connection_id
 GROUP BY GROUPING SETS ((p.id,p.since),(p.id,p.since,r.request_type),(p.id,p.since,r.connection_id))
 ORDER BY p.id,dimension,r.request_type,r.connection_id`, now)
	periods := M{}
	for _, raw := range rows {
		id := str(raw, "period")
		period, exists := periods[id].(M)
		if !exists {
			period = M{"since": raw["since"], "by_request_type": []M{}, "by_connection": []M{}}
			periods[id] = period
		}
		switch str(raw, "dimension") {
		case "total":
			period["total"] = raw
		case "request_type":
			if raw["request_type"] != nil {
				period["by_request_type"] = append(period["by_request_type"].([]M), raw)
			}
		case "connection":
			if raw["connection_id"] != nil {
				period["by_connection"] = append(period["by_connection"].([]M), raw)
			}
		}
	}
	labels := M{"chat_context_embedding": "Индексация контекста чата", "chat_context_search": "Поиск в контексте чата", "embedding_index": "Индексация базы знаний", "embedding_search": "Поиск по базе знаний", "embedding_check": "Проверка модели эмбеддингов",
		"tool_catalog_index": "Индексация каталога инструментов", "tool_catalog_search": "Поиск по каталогу инструментов"}
	for _, kind := range q.llmAnalysisTypes() {
		labels[str(kind, "id")] = kind["label"]
	}
	return M{"generated_at": now, "periods": periods, "request_types": labels}
}
