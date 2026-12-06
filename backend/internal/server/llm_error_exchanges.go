package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	stdhash "hash"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const llmErrorResponseLimit = 16 << 20

// Scoped to one model decision, including its provider retries. Only persist
// a successful HTTP exchange if its batch later fails the execution contract.
type chatBatchTrace struct {
	capture    *llmErrorCapture
	output     string
	wireSchema json.RawMessage
}

func (t *chatBatchTrace) saveRejection(details M) any {
	if t == nil || t.capture == nil {
		return nil
	}
	c := t.capture
	// JSONB reorders object properties. The order in the generation grammar
	// matters to some providers, so retain its serialized form as well.
	details["wire_schema_json"] = string(t.wireSchema)
	details["wire_verdict"] = chatWireVerdict(string(t.wireSchema), t.output)
	c.dispatch = details
	c.history.event("tool.rejected", details)
	c.save("tool_call_rejected", "Исполнитель отклонил вызов инструмента", t.output)
	if !c.saved {
		return nil
	}
	return c.savedID
}

// Evaluate the actual provider text against the transport grammar, before
// unwrapping, resolving references or applying tool defaults. This is purely
// diagnostic: it never changes the decision or submits another inference.
func chatWireVerdict(rawSchema, output string) string {
	if rawSchema == "" || output == "" {
		return "missing_evidence"
	}
	definition, err := jsonschema.UnmarshalJSON(strings.NewReader(rawSchema))
	if err != nil {
		return "schema_unavailable"
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	const uri = "urn:ai-secretary:recorded-response"
	if err := compiler.AddResource(uri, definition); err != nil {
		return "schema_unavailable"
	}
	schema, err := compiler.Compile(uri)
	if err != nil {
		return "schema_unavailable"
	}
	answer, err := jsonschema.UnmarshalJSON(strings.NewReader(output))
	if err != nil {
		return "invalid_json"
	}
	if schema.Validate(answer) != nil {
		return "wire_schema_violation"
	}
	return "wire_schema_valid"
}

type llmErrorCapture struct {
	history            *chatHistory
	historyPending     []byte
	historyOffset      int
	savedID            int64
	dispatch           M
	server             *Server
	call               AnalysisRequest
	cfg                M
	recentID           int64
	request            any
	sent, saved        bool
	attempt, status    int
	body               bytes.Buffer
	bytes              int64
	digest             stdhash.Hash
	eof                bool
	length             int64
	generationComplete bool
	finishReason       string
}

func (c *llmErrorCapture) start(attempt int) {
	c.finishHistoryAttempt()
	c.historyOffset = 0
	c.attempt, c.status, c.saved, c.sent = attempt, 0, false, false
	c.body.Reset()
	c.bytes, c.length, c.eof = 0, -1, false
	c.generationComplete = false
	c.finishReason = ""
	c.digest = sha256.New()
}

func (c *llmErrorCapture) write(data []byte) {
	if c.history != nil {
		c.historyPending = append(c.historyPending, data...)
		c.historyResponse(false)
	}
	if c.digest == nil {
		c.digest = sha256.New()
	}
	c.bytes += int64(len(data))
	_, _ = c.digest.Write(data)
	if remaining := llmErrorResponseLimit - c.body.Len(); remaining > 0 {
		_, _ = c.body.Write(data[:min(remaining, len(data))])
	}
}

type llmErrorBody struct {
	io.ReadCloser
	capture *llmErrorCapture
	cancel  context.CancelFunc
}

func (b *llmErrorBody) Read(data []byte) (int, error) {
	n, err := b.ReadCloser.Read(data)
	b.capture.write(data[:n])
	if err == io.EOF {
		b.capture.eof = true
	}
	return n, err
}
func (b *llmErrorBody) Close() error {
	b.cancel()
	return b.ReadCloser.Close()
}

// Error bodies need to be recorded even when the normal parser never reads
// them. Keep a faulty HTTP endpoint from delaying retry/error reporting.
func (c *llmErrorCapture) readHTTPError(response *http.Response, cancel context.CancelFunc) {
	timer := time.AfterFunc(2*time.Second, cancel)
	var body io.Reader = response.Body
	if c.history == nil {
		body = io.LimitReader(body, llmErrorResponseLimit+1)
	}
	_, _ = io.Copy(io.Discard, body)
	timer.Stop()
	_ = response.Body.Close()
}

func (c *llmErrorCapture) scrub(text string) string {
	if key := str(c.cfg, "api_key"); key != "" {
		encoded, _ := json.Marshal(key)
		text = strings.ReplaceAll(text, string(encoded[1:len(encoded)-1]), "[REDACTED]")
		text = strings.ReplaceAll(text, key, "[REDACTED]")
	}
	return text
}

func (c *llmErrorCapture) scrubValue(value any) any {
	switch v := value.(type) {
	case string:
		if key := str(c.cfg, "api_key"); key != "" {
			v = strings.ReplaceAll(v, key, "[REDACTED]")
		}
		return strings.ReplaceAll(v, "\x00", "�")
	case map[string]any:
		out := map[string]any{}
		for key, item := range v {
			out[c.scrubValue(key).(string)] = c.scrubValue(item)
		}
		return out
	case []any:
		for i, item := range v {
			v[i] = c.scrubValue(item)
		}
	}
	return value
}

func (c *llmErrorCapture) save(outcome, message, output string) {
	if c.saved {
		return
	}
	// A cancelled request that was still paused/queued has no failed exchange.
	if !c.sent && outcome == "cancelled" {
		return
	}
	request, err := json.Marshal(c.request)
	if err != nil {
		request = []byte("null")
	}
	var safeRequest any
	if json.Unmarshal(request, &safeRequest) != nil {
		safeRequest = nil
	}
	safeRequest = c.scrubValue(safeRequest)
	raw := c.scrub(c.body.String())
	valid := utf8.ValidString(raw)
	data := M{"request": safeRequest, "request_sent": c.sent, "response": strings.ToValidUTF8(strings.ReplaceAll(raw, "\x00", "�"), "�"),
		"generation_complete": c.generationComplete,
		"finish_reason":       c.finishReason,
		"response_bytes":      c.bytes, "response_truncated": c.bytes > int64(c.body.Len()),
		"response_complete": c.eof || (c.length >= 0 && c.bytes >= c.length), "response_utf8_valid": valid,
		"output": strings.ReplaceAll(c.scrub(output), "\x00", "�"), "error": message, "http_attempt": c.attempt, "http_status": c.status,
		"provider": c.cfg["provider"], "connection_id": telemetryConnectionID(c.cfg),
		"schema": c.call.Schema, "app_version": c.server.Version,
		"retry_kind": string(c.call.Retry.Kind), "retry_id": c.call.Retry.ID}
	if c.dispatch != nil {
		var dispatch any
		encoded, err := json.Marshal(c.dispatch)
		if err != nil || json.Unmarshal(encoded, &dispatch) != nil {
			slog.Warn("Tool rejection could not be encoded")
			return
		}
		data["dispatch"] = c.scrubValue(dispatch)
	}
	if c.digest != nil {
		data["response_sha256"] = hex.EncodeToString(c.digest.Sum(nil))
	}
	if !valid || strings.ContainsRune(raw, 0) {
		data["response_base64"] = base64.StdEncoding.EncodeToString([]byte(raw))
	}
	var recent any
	if c.recentID > 0 {
		recent = c.recentID
	}
	payload, err := json.Marshal(data)
	if err != nil {
		slog.Warn("LLM error exchange could not be encoded")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err = c.server.Pool.QueryRow(ctx, `INSERT INTO llm_error_exchanges(request_id,request_type,model,outcome,exchange) VALUES($1,$2,$3,$4,$5) RETURNING id`,
		recent, string(c.call.Purpose), str(c.cfg, "model"), outcome, payload).Scan(&c.savedID)
	if err != nil {
		slog.Warn("LLM error exchange could not be saved")
		return
	}
	c.saved = true
	_, _ = c.server.Pool.Exec(ctx, `DELETE FROM llm_error_exchanges WHERE created_at<now()-interval '90 days'`)
}

func (s *Server) llmErrorRoutes() {
	s.route("GET /api/v1/system/llm-errors", false, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		before := q.paramInt("before", 0, 0, 2147483647)
		request := q.paramInt("request_id", 0, 0, 2147483647)
		limit := q.paramInt("limit", 30, 1, 100)
		rows := q.rows(`SELECT id,request_id,created_at,request_type,model,outcome,
 exchange->>'error' AS error,exchange->>'http_status' AS http_status,
 exchange->>'response_truncated' AS response_truncated
 FROM llm_error_exchanges WHERE ($1=0 OR id<$1) AND ($2=0 OR request_id=$2)
 ORDER BY id DESC LIMIT $3`, before, request, limit+1)
		hasMore := len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		return M{"items": rows, "has_more": hasMore}
	})
	s.route("GET /api/v1/system/llm-errors/{id}", false, func(q *request) any {
		id, err := strconv.ParseInt(q.r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			fail(422, "Invalid LLM error ID")
		}
		q.w.Header().Set("Cache-Control", "no-store")
		record := q.one("SELECT * FROM llm_error_exchanges WHERE id=$1", id)
		exchange := obj(record, "exchange")
		dispatch := obj(exchange, "dispatch")
		if record["outcome"] == "tool_call_rejected" && len(dispatch) > 0 && dispatch["wire_verdict"] == nil {
			dispatch["wire_verdict"] = chatWireVerdict(str(dispatch, "wire_schema_json"), str(exchange, "output"))
			exchange["dispatch"] = dispatch
			record["exchange"] = exchange
		}
		return record
	})
}
