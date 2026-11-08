package support

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var aggregateSQL = map[string]map[string]string{
	"processing": {
		"events_delayed":    "SELECT count(*) FROM communication_events WHERE analysis_state='PENDING' AND next_analysis_at>now()",
		"events_failed":     "SELECT count(*) FROM communication_events WHERE analysis_state='FAILED'",
		"topics_pending":    "SELECT count(*) FROM conversation_threads WHERE topic_summary_status='PENDING'",
		"topics_processing": "SELECT count(*) FROM conversation_threads WHERE topic_summary_status='PROCESSING'",
		"topics_failed":     "SELECT count(*) FROM conversation_threads WHERE topic_summary_status='FAILED'",
		"topics_exhausted":  "SELECT count(*) FROM conversation_threads WHERE topic_summary_status='FAILED' AND topic_summary_attempts>=3",
		"topics_stale":      "SELECT count(*) FROM conversation_threads WHERE topic_summary_status='PROCESSING' AND updated_at<now()-interval '30 minutes'",
		"chat_delayed":      "SELECT count(*) FROM chat_requests WHERE status='PENDING' AND next_attempt_at>now()",
		"active_llm":        "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND phase='running' AND lease_until>now()",
		"waiting_llm":       "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND phase='waiting' AND lease_until>now()",
		"expired_llm":       "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND lease_until<now()",
		"paused":            "SELECT count(*) FROM system_settings WHERE id=1 AND payload::jsonb->'worker'->>'processing_paused'='true'",
	},
	"rag": {
		"documents":                "SELECT count(*) FROM rag_documents",
		"pending":                  "SELECT count(*) FROM rag_documents WHERE state='PENDING'",
		"processing":               "SELECT count(*) FROM rag_documents WHERE state='PROCESSING'",
		"ready":                    "SELECT count(*) FROM rag_documents WHERE state='READY'",
		"failed":                   "SELECT count(*) FROM rag_documents WHERE state='FAILED'",
		"retry_delayed":            "SELECT count(*) FROM rag_documents WHERE state='FAILED' AND retry_at>now()",
		"chunks":                   "SELECT count(*) FROM rag_chunks",
		"chunks_with_embedding":    "SELECT count(*) FROM rag_chunks WHERE embedding IS NOT NULL",
		"chunks_without_embedding": "SELECT count(*) FROM rag_chunks WHERE embedding IS NULL",
	},
	"database": {
		"server_version":    "SELECT current_setting('server_version_num')::bigint",
		"pgvector":          "SELECT count(*) FROM pg_extension WHERE extname='vector'",
		"pg_trgm":           "SELECT count(*) FROM pg_extension WHERE extname='pg_trgm'",
		"blocked":           "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock'",
		"long_transactions": "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND xact_start<now()-interval '5 minutes'",
		"connections":       "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()",
	},
	"queues": {
		"events_pending":    "SELECT count(*) FROM communication_events WHERE analysis_state='PENDING'",
		"events_processing": "SELECT count(*) FROM communication_events WHERE analysis_state='PROCESSING'",
		"events_failed":     "SELECT count(*) FROM communication_events WHERE analysis_state='FAILED'",
		"chat_pending":      "SELECT count(*) FROM chat_requests WHERE status='PENDING'",
		"chat_processing":   "SELECT count(*) FROM chat_requests WHERE status='PROCESSING'",
		"workflow_running":  "SELECT count(*) FROM wf_runs WHERE state='RUNNING'",
		"paused":            "SELECT count(*) FROM system_settings WHERE id=1 AND payload::jsonb->'worker'->>'processing_paused'='true'",
		"expired_leases":    "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND lease_until<now()",
	},
	"invariants": {
		"tasks_without_source":         "SELECT count(*) FROM tasks WHERE NOT manually_created AND source_event_id IS NULL",
		"empty_tasks":                  "SELECT count(*) FROM tasks WHERE NOT manually_created AND btrim(coalesce(description,''))='' AND btrim(coalesce(evidence,''))=''",
		"orphan_calendar_links":        "SELECT count(*) FROM meeting_results r LEFT JOIN meetings m ON m.id=r.calendar_meeting_id WHERE r.calendar_meeting_id IS NOT NULL AND m.id IS NULL",
		"transcripts_without_calendar": "SELECT count(*) FROM meeting_results WHERE calendar_meeting_id IS NULL",
	},
	"llm": {
		// chat_batch_* metrics read chat_activity, created at schema 99; hosts
		// skip them on older revisions via aggregateSQLMinRevision below.
		"chat_batch_completed":     "SELECT count(*) FROM chat_activity WHERE kind='program_completed' AND created_at>now()-interval '1 day'",
		"chat_batch_first_attempt": "SELECT count(*) FROM chat_activity WHERE kind='program_completed' AND coalesce((details->>'corrections')::int,0)=0 AND created_at>now()-interval '1 day'",
		"chat_batch_fallback":      "SELECT count(*) FROM chat_activity WHERE kind='program_fallback' AND created_at>now()-interval '1 day'",
		"chat_batch_errors":        "SELECT count(*) FROM chat_activity WHERE kind='program_error' AND created_at>now()-interval '1 day'",
		"chat_batch_paused":        "SELECT count(*) FROM chat_activity WHERE kind='pause' AND details->>'outcome'='paused' AND created_at>now()-interval '1 day'",
		"chat_batch_cancelled":     "SELECT count(*) FROM chat_activity WHERE kind='program_cancelled' AND created_at>now()-interval '1 day'",
		"connections":              "SELECT count(*) FROM llm_connections",
		"enabled":                  "SELECT count(*) FROM llm_connections WHERE enabled",
		"running":                  "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND phase='running'",
		"waiting":                  "SELECT count(*) FROM llm_recent_requests WHERE outcome='pending' AND phase='waiting'",
		"timeouts":                 "SELECT count(*) FROM llm_recent_requests WHERE started_at>now()-interval '1 day' AND outcome='timeout'",
		"context_errors":           "SELECT count(*) FROM llm_recent_requests WHERE started_at>now()-interval '1 day' AND outcome='context_limit'",
		"format_errors":            "SELECT count(*) FROM llm_recent_requests WHERE started_at>now()-interval '1 day' AND outcome='invalid_response'",
		"provider_errors":          "SELECT count(*) FROM llm_recent_requests WHERE started_at>now()-interval '1 day' AND outcome='provider_error'",
		"completed":                "SELECT count(*) FROM llm_recent_requests WHERE started_at>now()-interval '1 day' AND outcome='success'",
	},

	"sources": {
		"sources":       "SELECT count(*) FROM communication_sources",
		"enabled":       "SELECT count(*) FROM communication_sources WHERE enabled",
		"failed":        "SELECT count(*) FROM communication_sources WHERE coalesce(last_error,'')<>''",
		"cursors":       "SELECT count(*) FROM source_cursors",
		"events":        "SELECT count(*) FROM communication_events",
		"orphan_events": "SELECT count(*) FROM communication_events e LEFT JOIN communication_sources s ON s.id=e.source_id WHERE s.id IS NULL",
	},
	"plugins": {
		"installed":        "SELECT count(*) FROM plugin_installations",
		"enabled":          "SELECT count(*) FROM plugin_installations WHERE enabled",
		"failed":           "SELECT count(*) FROM component_statuses WHERE component_type='plugin' AND status='ERROR'",
		"workflow_failed":  "SELECT count(*) FROM wf_runs WHERE state='FAILED'",
		"workflow_pending": "SELECT count(*) FROM wf_runs WHERE state='PENDING'",
	},
}

// aggregateSQLMinRevision lists metrics whose relations appeared after the
// supported range floor. Hosts skip them on older installations instead of
// failing the whole tool: a plain query cannot reference a missing relation,
// not even inside an untaken CASE branch (the planner resolves every table).
var aggregateSQLMinRevision = map[string]map[string]int64{
	"llm": {
		"chat_batch_completed":     99,
		"chat_batch_first_attempt": 99,
		"chat_batch_fallback":      99,
		"chat_batch_errors":        99,
		"chat_batch_paused":        99,
		"chat_batch_cancelled":     99,
	},
}

func (h *LocalHost) databaseProbe(ctx context.Context, name string) Result {
	conn, e := h.db(ctx)
	if e != nil {
		return Result{Status: "unavailable"}
	}
	defer conn.Close(context.Background())
	m := map[string]int64{}
	if name == "database" {
		m["connected"] = 1
	}
	rev, e := diagnosticRevision(ctx, conn)
	if e != nil {
		return Result{Status: "failed", Metrics: m}
	}
	if name == "database" {
		m["schema_revision"] = rev
	} else if !diagnosticSchemaSupported(rev) {
		return Result{Status: "unsupported"}
	}
	for key, sql := range aggregateSQL[name] {
		if revision := aggregateSQLMinRevision[name][key]; revision > 0 && rev < revision {
			continue
		}
		var n int64
		if conn.QueryRow(ctx, sql).Scan(&n) != nil {
			return Result{Status: "failed", Metrics: m}
		}
		m[key] = n
	}
	return report(m)
}
func (h *LocalHost) llmProbe(ctx context.Context, target int) Result {
	conn, e := h.db(ctx)
	if e != nil {
		return Result{Status: "unavailable"}
	}
	defer conn.Close(context.Background())
	var provider, base, model, encrypted string
	if target == 0 {
		var raw []byte
		if conn.QueryRow(ctx, "SELECT payload FROM system_settings WHERE id=1").Scan(&raw) != nil {
			return Result{Status: "unavailable"}
		}
		var cfg struct {
			LLM struct {
				Provider string `json:"provider"`
				Base     string `json:"base_url"`
				Model    string `json:"model"`
			} `json:"llm"`
			Default string `json:"llm_default_connection_id"`
			Key     string `json:"llm_api_key_encrypted"`
		}
		if json.Unmarshal(raw, &cfg) != nil {
			return Result{Status: "failed"}
		}
		provider, base, model, encrypted = cfg.LLM.Provider, cfg.LLM.Base, cfg.LLM.Model, cfg.Key
		if cfg.Default != "" {
			if conn.QueryRow(ctx, "SELECT provider,base_url,model,api_key_encrypted FROM llm_connections WHERE enabled AND id=$1", cfg.Default).Scan(&provider, &base, &model, &encrypted) != nil {
				return Result{Status: "unavailable"}
			}
		}
	} else {
		if conn.QueryRow(ctx, "SELECT provider,base_url,model,api_key_encrypted FROM llm_connections WHERE enabled ORDER BY id OFFSET $1 LIMIT 1", target-1).Scan(&provider, &base, &model, &encrypted) != nil {
			return Result{Status: "unavailable"}
		}
	}
	u, e := url.Parse(base)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || model == "" {
		return Result{Status: "unavailable"}
	}
	var key string
	if encrypted != "" {
		key, e = h.decryptSecret(encrypted)
		if e != nil {
			return Result{Status: "permission_denied"}
		}
	}
	contextLength, parallel := 0, 1
	if provider == "llama_cpp" {
		// The core merges adjacent preconfiguration and saved global settings.
		// Never guess the bundled engine's allocation and resize a resident runner.
		state, status, err := h.http(ctx, "GET", h.api()+"/api/v1/admin/settings", nil, "")
		if err != nil || status != 200 {
			return Result{Status: "unavailable"}
		}
		settings, _ := state["settings"].(map[string]any)
		llm, _ := settings["llm"].(map[string]any)
		contextLength = int(number(llm, "context_length"))
		if contextLength < 4096 || contextLength > 131072 {
			return Result{Status: "unavailable"}
		}
		if n := int(number(llm, "max_parallel_requests")); n >= 1 && n <= 16 {
			parallel = n
		}
	}
	return h.syntheticLLM(ctx, provider, strings.TrimRight(base, "/"), model, key, contextLength, parallel)
}
func (h *LocalHost) syntheticLLM(ctx context.Context, provider, base, model, key string, contextLength, parallel int) Result {
	schema := map[string]any{"type": "object", "properties": map[string]any{"support_ok": map[string]any{"type": "boolean"}}, "required": []string{"support_ok"}, "additionalProperties": false}
	payload := map[string]any{"model": model, "stream": true, "messages": []map[string]string{{"role": "user", "content": "Synthetic support test. Return exactly {\"support_ok\":true}."}}}
	endpoint := base + "/api/chat"
	openai := provider != "ollama"
	if openai {
		if !strings.HasSuffix(base, "/v1") {
			base += "/v1"
		}
		endpoint = base + "/chat/completions"
		payload["max_tokens"] = 256
		if provider == "llama_cpp" {
			if contextLength < 4096 || contextLength > 131072 {
				return Result{Status: "unavailable"}
			}
			payload["local_context_length"], payload["local_parallel"] = contextLength, parallel
		}
		payload["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "support_probe", "schema": schema}}
	} else {
		payload["think"] = false
		payload["format"] = schema
		payload["truncate"], payload["shift"] = false, false
		payload["options"] = map[string]any{"num_predict": 256, "num_gpu": -1}
		payload["keep_alive"] = -1
	}
	b, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	start := time.Now()
	client := *h.Client
	client.Timeout = 60 * time.Second
	res, e := client.Do(req)
	if e != nil {
		return Result{Status: "unavailable"}
	}
	defer res.Body.Close()
	m := map[string]int64{"reachable": 1, "http_status": int64(res.StatusCode)}
	if res.StatusCode != 200 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		lower := strings.ToLower(string(raw))
		m["context_error"] = boolean(strings.Contains(lower, "context") || strings.Contains(lower, "too many tokens"))
		m["auth_error"] = boolean(res.StatusCode == 401 || res.StatusCode == 403)
		return Result{Status: "failed", Metrics: m}
	}
	var answer strings.Builder
	completed := false
	m["streaming"] = boolean(!strings.Contains(res.Header.Get("Content-Type"), "application/json"))
	if m["streaming"] == 0 {
		return Result{Status: "failed", Metrics: m}
	}
	scanner := bufio.NewScanner(io.LimitReader(res.Body, 1<<20))
	scanner.Buffer(make([]byte, 4096), 64<<10)
	for scanner.Scan() {
		line := scanner.Text()
		if openai {
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if line == "[DONE]" {
				completed = true
				break
			}
		}
		var frame struct {
			Error      json.RawMessage `json:"error"`
			DoneReason string          `json:"done_reason"`
			Message    struct {
				Content  string `json:"content"`
				Thinking string `json:"thinking"`
			} `json:"message"`
			Done    bool `json:"done"`
			Choices []struct {
				Delta struct {
					Content          string `json:"content"`
					Reasoning        string `json:"reasoning"`
					ReasoningContent string `json:"reasoning_content"`
				} `json:"delta"`
				Finish string `json:"finish_reason"`
			} `json:"choices"`
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if json.Unmarshal([]byte(line), &frame) != nil {
			m["invalid_stream"] = 1
			continue
		}
		if len(frame.Error) > 0 && string(frame.Error) != "null" {
			m["provider_error"] = 1
			break
		}
		content, thinking := frame.Message.Content, frame.Message.Thinking
		if openai && len(frame.Choices) > 0 {
			content = frame.Choices[0].Delta.Content
			thinking = frame.Choices[0].Delta.Reasoning + frame.Choices[0].Delta.ReasoningContent
			completed = completed || frame.Choices[0].Finish != ""
			if frame.Choices[0].Finish == "length" {
				m["token_limit"] = 1
			}
		}
		if content != "" {
			m["fragments"]++
			if answer.Len() < 4096 {
				answer.WriteString(content)
			}
		}
		if thinking != "" {
			m["reasoning_fragments"]++
		}
		completed = completed || frame.Done
		if frame.DoneReason == "length" {
			m["token_limit"] = 1
		}
	}
	var parsed map[string]any
	m["structured_valid"] = boolean(scanner.Err() == nil && completed && m["provider_error"] == 0 && m["invalid_stream"] == 0 && m["token_limit"] == 0 && json.Unmarshal([]byte(answer.String()), &parsed) == nil && len(parsed) == 1 && parsed["support_ok"] == true)
	m["elapsed_ms"] = time.Since(start).Milliseconds()
	r := report(m)
	if m["structured_valid"] == 0 {
		r.Status = "failed"
	}
	return r
}
