package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const chatHistorySize = 32 << 20
const chatHistoryFiles = 8

const historyConsentSQL = `coalesce((SELECT payload::jsonb #> '{llm,chat_history_logging}'='true'::jsonb FROM system_settings WHERE id=1),$1)`

func (s *Server) historyDefault() bool {
	return boolean(obj(M(s.Config.Preconfiguration.Settings), "llm"), "chat_history_logging")
}

type chatHistory struct {
	server                                                   *Server
	dir, requestID, sessionID, runID, stepID, callID, secret string
}

// Use a separate connection so a logging error cannot abort the chat transaction.
// The creator supplies the session ID while its new request is not yet committed.
func (q *request) historyFor(id any) *chatHistory {
	requestID := toString(id)
	if !validUUID(requestID) || q.server == nil || q.server.Pool == nil {
		return nil
	}
	var sessionID string
	var enabled bool
	ctx, cancel := context.WithTimeout(q.Context, time.Second)
	defer cancel()
	err := q.server.Pool.QueryRow(ctx, `SELECT coalesce((SELECT session_id::text FROM chat_requests WHERE id=$2),$3::text), `+historyConsentSQL, q.server.historyDefault(), requestID, q.historySession).Scan(&sessionID, &enabled)
	if err != nil || !enabled {
		return nil
	}
	return &chatHistory{server: q.server, dir: filepath.Join(q.server.Config.DataDir, "logs", "chat-history"), requestID: requestID, sessionID: sessionID, runID: str(q.workflowRun, "id"), stepID: q.historyStepID}
}

func (q *request) historyEvent(id any, kind string, data any) {
	q.historyFor(id).event(kind, data)
}

func (h *chatHistory) event(kind string, data any) {
	if h == nil {
		return
	}
	// A provider call can outlive the UI request that disabled logging. Use
	// a fresh snapshot, also when the workflow context was cancelled by Stop.
	if h.callID != "" && h.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		var enabled bool
		err := h.server.Pool.QueryRow(ctx, `SELECT `+historyConsentSQL, h.server.historyDefault()).Scan(&enabled)
		cancel()
		if err != nil || !enabled {
			return
		}
	}
	entry := M{"time": time.Now().UTC(), "event": kind, "session_id": h.sessionID, "request_id": h.requestID, "data": data}
	if h.runID != "" {
		entry["run_id"] = h.runID
	}
	if h.stepID != "" {
		entry["step_id"] = h.stepID
	}
	if h.callID != "" {
		entry["call_id"] = h.callID
	}
	line, err := json.Marshal(entry)
	if err == nil && h.secret != "" {
		encoded, _ := json.Marshal(h.secret)
		if bytes.Contains(line, encoded[1:len(encoded)-1]) {
			// Replace only JSON string values. A short configured credential must
			// never alter numbers, booleans or structural characters in the record.
			var value any
			decoder := json.NewDecoder(bytes.NewReader(line))
			decoder.UseNumber()
			if err = decoder.Decode(&value); err == nil {
				line, err = json.Marshal(maskHistoryValue(value, h.secret))
			}
		}
	}
	if err == nil {
		err = h.append(line)
	}
	if err != nil {
		slog.Warn("Cannot write chat history", "request_id", h.requestID, "event", kind, "error", err)
	}
}

func maskHistoryValue(v any, secret string) any {
	switch item := v.(type) {
	case string:
		return strings.ReplaceAll(item, secret, "[REDACTED]")
	case []any:
		for i := range item {
			item[i] = maskHistoryValue(item[i], secret)
		}
	case map[string]any:
		for k, child := range item {
			item[k] = maskHistoryValue(child, secret)
		}
	}
	return v
}

func (h *chatHistory) append(line []byte) error {
	if err := os.MkdirAll(h.dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(h.dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = lockChatHistory(lock); err != nil {
		return err
	}
	path := filepath.Join(h.dir, "history.jsonl")
	if len(line) < chatHistorySize {
		return appendHistoryLine(path, line)
	}
	// Split exceptional oversized events into independently valid JSON lines.
	id := newID()
	const partSize = 1 << 20
	for pos := 0; pos < len(line); pos += partSize {
		part, err := json.Marshal(M{"event": "fragment", "event_id": id, "request_id": h.requestID, "session_id": h.sessionID, "part": pos/partSize + 1, "parts": (len(line) + partSize - 1) / partSize, "base64": base64.StdEncoding.EncodeToString(line[pos:min(pos+partSize, len(line))])})
		if err != nil {
			return err
		}
		if err = appendHistoryLine(path, part); err != nil {
			return err
		}
	}
	return nil
}

func appendHistoryLine(path string, line []byte) error {
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil && info.Size()+int64(len(line))+1 > chatHistorySize {
		from := func(i int) string {
			if i == 0 {
				return path
			}
			return fmt.Sprintf("%s.%d", path, i)
		}
		for i := chatHistoryFiles - 1; i > 0; i-- {
			if err := os.Rename(from(i-1), from(i)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(append(line, '\n'))
	return errors.Join(writeErr, f.Close())
}

func (c *llmErrorCapture) finishHistoryAttempt() {
	if c.history == nil || c.attempt == 0 {
		return
	}
	c.historyResponse(true)
	c.history.event("llm.attempt_end", M{"attempt": c.attempt, "http_status": c.status, "received_bytes": c.bytes, "content_length": c.length, "eof": c.eof, "generation_complete": c.generationComplete, "finish_reason": c.finishReason})
}

// Save the bytes consumed from each HTTP attempt, including partial responses.
// Keep UTF-8 characters and the configured credential intact across chunk boundaries.
func (c *llmErrorCapture) historyResponse(final bool) {
	if c.history == nil {
		return
	}
	const chunk = 64 << 10
	key := c.history.secret
	for len(c.historyPending) > 0 && (final || len(c.historyPending) >= chunk+len(key)+utf8.UTFMax) {
		n := min(chunk, len(c.historyPending))
		for n < len(c.historyPending) && n > 0 && !utf8.RuneStart(c.historyPending[n]) {
			n--
		}
		if n == 0 {
			n = min(chunk, len(c.historyPending))
		}
		if len(key) > 1 && n < len(c.historyPending) {
			start := max(0, n-len(key)+1)
			if i := strings.Index(string(c.historyPending[start:min(len(c.historyPending), n+len(key)-1)]), key); i >= 0 && start+i < n && start+i+len(key) > n {
				n = start + i
			}
		}
		part := c.historyPending[:n]
		fields := M{"attempt": c.attempt, "offset": c.historyOffset, "http_status": c.status}
		if utf8.Valid(part) {
			fields["body"] = string(part)
		} else {
			fields["body_base64"] = base64.StdEncoding.EncodeToString([]byte(c.scrub(string(part))))
		}
		c.history.event("llm.response", fields)
		c.historyOffset += n
		c.historyPending = c.historyPending[n:]
	}
}
