package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultIdleTimeout mirrors codex's stream_idle_timeout (300s), reset by
// every received event.
const DefaultIdleTimeout = 300 * time.Second

// Provider describes one Responses-API endpoint plus auth, mirroring the
// subset of codex-model-provider-info a harness needs.
type Provider struct {
	BaseURL     string // e.g. https://api.openai.com/v1
	APIKey      string // sent as Authorization: Bearer
	Headers     map[string]string
	SessionID   string        // sent as the session-id header
	MaxRetries  int           // transport-level attempts (default 4)
	IdleTimeout time.Duration // per-event stream idle timeout (default 300s)
	HTTP        *http.Client
}

// Client talks to one provider.
type Client struct{ p Provider }

// New builds a Client, filling provider defaults.
func New(p Provider) *Client {
	if p.MaxRetries <= 0 {
		p.MaxRetries = 4
	}
	if p.IdleTimeout <= 0 {
		p.IdleTimeout = DefaultIdleTimeout
	}
	if p.HTTP == nil {
		p.HTTP = &http.Client{}
	}
	return &Client{p: p}
}

// HTTPError is a non-2xx response from the endpoint.
type HTTPError struct {
	StatusCode int
	Code       string
	Message    string
	RetryAfter time.Duration // parsed from a seconds-based Retry-After header
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("llm: http %d (%s): %s", e.StatusCode, e.Code, e.Message)
}

// Retriable reports whether the request may be retried (5xx/429/408).
func (e *HTTPError) Retriable() bool {
	return e.StatusCode >= 500 ||
		e.StatusCode == http.StatusTooManyRequests ||
		e.StatusCode == http.StatusRequestTimeout
}

// Retriable classifies an error for turn-level retry: context cancellation is
// never retried, HTTP/API errors defer to their own classification, and
// transport read errors / idle timeouts / EOF-before-completed are retried
// (a simplified CodexErr::retry_delay).
func Retriable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var he *HTTPError
	if errors.As(err, &he) {
		return he.Retriable()
	}
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Retryable
	}
	return true
}

// Stream sends the request and returns the event stream. Transport-level
// failures (connect errors, 5xx, 429) are retried with exponential backoff
// here (codex-client/src/retry.rs); mid-stream failures are surfaced to the
// caller for turn-level retry.
func (c *Client) Stream(ctx context.Context, req *Request) (*StreamReader, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	url := strings.TrimSuffix(c.p.BaseURL, "/") + "/responses"

	var lastErr error
	for attempt := 0; attempt <= c.p.MaxRetries; attempt++ {
		if attempt > 0 {
			if err := sleepBackoff(ctx, attempt, lastErr); err != nil {
				return nil, err
			}
		}
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "text/event-stream")
		if c.p.APIKey != "" {
			r.Header.Set("Authorization", "Bearer "+c.p.APIKey)
		}
		if c.p.SessionID != "" {
			r.Header.Set("session-id", c.p.SessionID)
		}
		for k, v := range c.p.Headers {
			r.Header.Set(k, v)
		}
		resp, err := c.p.HTTP.Do(r)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("llm: send: %w", err)
			continue
		}
		if resp.StatusCode/100 == 2 {
			return newStreamReader(resp, c.p.IdleTimeout), nil
		}
		herr := parseHTTPError(resp)
		resp.Body.Close()
		if !herr.Retriable() || ctx.Err() != nil {
			return nil, herr
		}
		lastErr = herr
	}
	return nil, lastErr
}

func parseHTTPError(resp *http.Response) *HTTPError {
	e := &HTTPError{StatusCode: resp.StatusCode}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
		e.RetryAfter = time.Duration(secs) * time.Second
	}
	var wire struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &wire) == nil {
		switch {
		case wire.Error != nil:
			e.Code, e.Message = wire.Error.Code, wire.Error.Message
		case wire.Code != "":
			e.Code, e.Message = wire.Code, wire.Message
		}
	}
	if e.Message == "" {
		e.Message = strings.TrimSpace(string(body))
	}
	return e
}

// sleepBackoff waits base*2^(attempt-1) with ±10% jitter, honoring a longer
// server-directed Retry-After when present (codex-client retry policy).
func sleepBackoff(ctx context.Context, attempt int, cause error) error {
	delay := time.Duration(200*time.Millisecond) << (attempt - 1)
	if delay > 30*time.Second {
		delay = 30 * time.Second
	}
	var he *HTTPError
	if errors.As(cause, &he) && he.RetryAfter > delay {
		delay = he.RetryAfter
	}
	jitter := time.Duration(float64(delay) * (0.9 + 0.2*rand.Float64()))
	t := time.NewTimer(jitter)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type frame struct {
	ev  StreamEvent
	err error
}

// StreamReader delivers decoded stream events. Frames are parsed on a
// background goroutine; Next applies the idle timeout and honors ctx.
type StreamReader struct {
	resp      *http.Response
	idle      time.Duration
	frames    chan frame
	closeOnce sync.Once
}

func newStreamReader(resp *http.Response, idle time.Duration) *StreamReader {
	sr := &StreamReader{
		resp:   resp,
		idle:   idle,
		frames: make(chan frame, 64),
	}
	go sr.readLoop()
	return sr
}

func (sr *StreamReader) readLoop() {
	defer close(sr.frames)
	r := bufio.NewReader(sr.resp.Body)
	for {
		data, err := readSSEFrame(r)
		if err != nil {
			// The consumer decides whether an ended stream is an error based
			// on whether a terminal event arrived (EOF before
			// response.completed is retriable).
			sr.frames <- frame{err: fmt.Errorf("llm: stream ended: %w", err)}
			return
		}
		if len(data) == 0 {
			continue
		}
		ev, err := ParseStreamEvent(data)
		if err != nil {
			sr.frames <- frame{err: err}
			return
		}
		if ev == nil {
			continue // ignored event type
		}
		sr.frames <- frame{ev: ev}
		switch ev.(type) {
		case Completed, Failed:
			// The terminal event carries everything; stop reading, mirroring
			// codex returning at response.completed before socket EOF.
			sr.resp.Body.Close()
			return
		}
	}
}

// Next returns the next event. It errors when the stream fails, is idle for
// IdleTimeout, or ctx is cancelled.
func (sr *StreamReader) Next(ctx context.Context) (StreamEvent, error) {
	var timer *time.Timer
	if sr.idle > 0 {
		timer = time.NewTimer(sr.idle)
		defer timer.Stop()
	}
	select {
	case f, ok := <-sr.frames:
		if !ok {
			return nil, io.EOF
		}
		if f.err != nil {
			return nil, f.err
		}
		return f.ev, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, fmt.Errorf("llm: stream idle for %v", sr.idle)
	}
}

// Close releases the HTTP body and drains the reader so its goroutine exits.
func (sr *StreamReader) Close() {
	sr.closeOnce.Do(func() { sr.resp.Body.Close() })
	for range sr.frames {
	}
}
