// Package mcpclient connects only to explicitly configured remote MCP endpoints.
package mcpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const MaxBody = 4 << 20

type Config struct {
	Endpoint, Transport, AuthMode, Header, Token string
	Timeout                                      time.Duration
}

type Tool struct {
	Name         string         `json:"name"`
	Title        string         `json:"title"`
	Description  string         `json:"description"`
	InputSchema  map[string]any `json:"input_schema"`
	OutputSchema map[string]any `json:"output_schema,omitempty"`
}

type Session struct {
	client    *mcp.ClientSession
	transport *http.Transport
	token     string
}

type Failure struct {
	Status  int
	Timeout bool
}

func (e *Failure) Error() string {
	if e.Timeout {
		return "MCP-сервер не ответил за отведённое время"
	}
	if e.Status == 401 || e.Status == 403 {
		return "MCP-сервер отклонил авторизацию; проверьте токен"
	}
	if e.Status > 0 {
		return fmt.Sprintf("MCP-сервер вернул HTTP %d", e.Status)
	}
	return "Не удалось выполнить запрос MCP; проверьте адрес, транспорт и доступность сервера"
}

func Validate(c Config) error {
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return errors.New("Укажите HTTP(S) URL MCP без пароля, параметров и фрагмента")
	}
	if c.Transport != "streamable_http" && c.Transport != "sse" {
		return errors.New("Выберите транспорт MCP: Streamable HTTP или SSE")
	}
	if c.Timeout < 5*time.Second || c.Timeout > 300*time.Second {
		return errors.New("Таймаут MCP должен быть от 5 до 300 секунд")
	}
	if c.AuthMode != "none" && c.AuthMode != "bearer" && c.AuthMode != "header" {
		return errors.New("Выберите способ авторизации MCP")
	}
	if c.AuthMode == "header" {
		if len(c.Header) == 0 || len(c.Header) > 128 {
			return errors.New("Укажите имя заголовка с API-ключом")
		}
		for _, r := range c.Header {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return errors.New("Некорректное имя заголовка MCP")
			}
		}
		if strings.HasPrefix(strings.ToLower(c.Header), "mcp-") {
			return errors.New("Этот заголовок управляется транспортом MCP")
		}
		switch strings.ToLower(c.Header) {
		case "host", "connection", "content-length", "content-type", "accept", "mcp-session-id", "mcp-protocol-version", "transfer-encoding", "cookie", "authorization", "proxy-authorization", "proxy-connection", "upgrade", "te", "trailer", "origin":
			return errors.New("Этот заголовок управляется транспортом MCP")
		}
	}
	if len(c.Token) > 8192 {
		return errors.New("Токен MCP слишком длинный")
	}
	for _, r := range c.Token {
		if r < 33 || r > 126 {
			return errors.New("Токен MCP содержит недопустимые символы")
		}
	}
	return nil
}

func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

type transport struct {
	base   http.RoundTripper
	config Config
	origin string
	status atomic.Int64
}
type body struct {
	io.Reader
	io.Closer
}

func (t *transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.User != nil || origin(r.URL) != t.origin {
		return nil, errors.New("MCP endpoint origin changed")
	}
	r = r.Clone(r.Context())
	r.Header = r.Header.Clone()
	if t.config.AuthMode == "bearer" {
		r.Header.Set("Authorization", "Bearer "+t.config.Token)
	}
	if t.config.AuthMode == "header" {
		r.Header.Set(t.config.Header, t.config.Token)
	}
	resp, err := t.base.RoundTrip(r)
	if resp != nil {
		if resp.StatusCode >= 400 {
			t.status.Store(int64(resp.StatusCode))
		}
		resp.Body = &body{Reader: io.LimitReader(resp.Body, MaxBody+1), Closer: resp.Body}
	}
	return resp, err
}

func Connect(ctx context.Context, c Config, version string) (*Session, error) {
	if err := Validate(c); err != nil {
		return nil, err
	}
	if c.AuthMode != "none" && c.Token == "" {
		return nil, &Failure{Status: 401}
	}
	u, _ := url.Parse(c.Endpoint)
	base := http.DefaultTransport.(*http.Transport).Clone()
	base.ResponseHeaderTimeout = c.Timeout
	base.IdleConnTimeout = 15 * time.Second
	tr := &transport{base: base, config: c, origin: origin(u)}
	client := &http.Client{Transport: tr, Timeout: c.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var wire mcp.Transport = &mcp.StreamableClientTransport{Endpoint: c.Endpoint, HTTPClient: client, MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: MaxBody}
	if c.Transport == "sse" {
		wire = &mcp.SSEClientTransport{Endpoint: c.Endpoint, HTTPClient: client, MaxEventSize: MaxBody}
	}
	sdk := mcp.NewClient(&mcp.Implementation{Name: "ai-secretary", Version: version}, &mcp.ClientOptions{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	session, err := sdk.Connect(ctx, wire, nil)
	if err != nil {
		base.CloseIdleConnections()
		return nil, &Failure{Status: int(tr.status.Load()), Timeout: errors.Is(ctx.Err(), context.DeadlineExceeded)}
	}
	return &Session{client: session, transport: base, token: c.Token}, nil
}
func (s *Session) Close() { _ = s.client.Close(); s.transport.CloseIdleConnections() }
func (s *Session) Info() (string, string) {
	if r := s.client.InitializeResult(); r != nil {
		name := ""
		if r.ServerInfo != nil {
			name = r.ServerInfo.Name
		}
		if s.token != "" {
			name = strings.ReplaceAll(name, s.token, "[скрыто]")
		}
		return name, r.ProtocolVersion
	}
	return "", ""
}
func object(v any) map[string]any {
	raw, err := json.Marshal(v)
	if err != nil || len(raw) > 65536 {
		return nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}
func (s *Session) Tools(ctx context.Context) ([]Tool, error) {
	tools := []Tool{}
	seen := map[string]bool{}
	bytes := 0
	for t, err := range s.client.Tools(ctx, nil) {
		if err != nil {
			return nil, &Failure{Timeout: errors.Is(ctx.Err(), context.DeadlineExceeded)}
		}
		if t == nil || t.Name == "" || len(t.Name) > 256 || len(t.Title) > 2000 || len(t.Description) > 16000 || seen[t.Name] || len(tools) >= 256 {
			return nil, errors.New("Каталог MCP содержит недопустимые или повторные инструменты")
		}
		input := object(t.InputSchema)
		if input == nil {
			return nil, errors.New("Инструмент MCP не содержит схему аргументов")
		}
		title, description := t.Title, t.Description
		if s.token != "" {
			title = strings.ReplaceAll(title, s.token, "[скрыто]")
			description = strings.ReplaceAll(description, s.token, "[скрыто]")
		}
		item := Tool{Name: t.Name, Title: title, Description: description, InputSchema: input, OutputSchema: object(t.OutputSchema)}
		raw, _ := json.Marshal(item)
		if s.token != "" && strings.Contains(string(raw), s.token) {
			return nil, errors.New("Каталог MCP содержит секрет авторизации")
		}
		bytes += len(raw)
		if bytes > 2<<20 {
			return nil, errors.New("Каталог MCP превышает допустимый размер")
		}
		seen[t.Name] = true
		tools = append(tools, item)
	}
	return tools, nil
}
func redact(value any, secret string) any {
	switch v := value.(type) {
	case string:
		if secret != "" {
			return strings.ReplaceAll(v, secret, "[скрыто]")
		}
	case map[string]any:
		for k, x := range v {
			v[k] = redact(x, secret)
		}
	case []any:
		for i, x := range v {
			v[i] = redact(x, secret)
		}
	}
	return value
}
func (s *Session) Call(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	result, err := s.client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		var rpc *jsonrpc.Error
		if errors.As(err, &rpc) && (rpc.Code == jsonrpc.CodeParseError || rpc.Code == jsonrpc.CodeInvalidRequest || rpc.Code == jsonrpc.CodeMethodNotFound || rpc.Code == jsonrpc.CodeInvalidParams) {
			return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": fmt.Sprintf("MCP: ошибка протокола %d", rpc.Code)}}}, nil
		}
		return nil, &Failure{Timeout: errors.Is(ctx.Err(), context.DeadlineExceeded)}
	}
	raw, err := json.Marshal(result)
	if err != nil || len(raw) > MaxBody {
		return nil, errors.New("Результат MCP превышает допустимый размер")
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		return nil, errors.New("MCP вернул некорректный результат")
	}
	return redact(out, s.token).(map[string]any), nil
}
