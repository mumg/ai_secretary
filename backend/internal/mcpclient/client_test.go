package mcpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRemoteTransportsAndAuthorization(t *testing.T) {
	for _, kind := range []string{"modern_json", "modern_sse", "legacy_http", "sse"} {
		t.Run(kind, func(t *testing.T) {
			options := &mcp.ServerOptions{}
			if kind == "legacy_http" || kind == "sse" {
				options.SupportedProtocolVersions = []string{"2025-11-25"}
			}
			sdk := mcp.NewServer(&mcp.Implementation{Name: "synthetic-mcp", Version: "1"}, options)
			var calls atomic.Int64
			sdk.AddTool(&mcp.Tool{Name: "synthetic_lookup", Description: "Find a synthetic record", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"key": map[string]any{"type": "string"}}, "required": []string{"key"}}}, func(ctx context.Context, r *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				calls.Add(1)
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "synthetic-result"}}, StructuredContent: map[string]any{"value": "synthetic-result"}}, nil
			})
			var handler http.Handler = mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, &mcp.StreamableHTTPOptions{Stateless: kind != "legacy_http", JSONResponse: kind != "modern_sse"})
			if kind == "sse" {
				handler = mcp.NewSSEHandler(func(*http.Request) *mcp.Server { return sdk }, nil)
			}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Synthetic-Key") != "synthetic-secret" {
					http.Error(w, "unauthorized", 401)
					return
				}
				handler.ServeHTTP(w, r)
			}))
			defer upstream.Close()
			transport := "streamable_http"
			if kind == "sse" {
				transport = "sse"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			session, err := Connect(ctx, Config{Endpoint: upstream.URL, Transport: transport, AuthMode: "header", Header: "X-Synthetic-Key", Token: "synthetic-secret", Timeout: 5 * time.Second}, "test")
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			tools, err := session.Tools(ctx)
			if err != nil || len(tools) != 1 || tools[0].Name != "synthetic_lookup" {
				t.Fatalf("catalog: %v %v", tools, err)
			}
			if calls.Load() != 0 {
				t.Fatal("discovery called a tool")
			}
			result, err := session.Call(ctx, tools[0].Name, map[string]any{"key": "synthetic-key"})
			if err != nil || result["structuredContent"].(map[string]any)["value"] != "synthetic-result" || calls.Load() != 1 {
				t.Fatalf("call: %v %v", result, err)
			}
			name, version := session.Info()
			if name != "synthetic-mcp" || version == "" {
				t.Fatal("missing server identity", name, version)
			}
		})
	}
}

func TestRemoteAuthenticationRedirectAndDeadline(t *testing.T) {
	var leaked atomic.Int64
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Add(1) }))
	defer other.Close()
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer remote.Close()
	c := Config{Endpoint: remote.URL, Transport: "streamable_http", AuthMode: "bearer", Token: "synthetic-private-token", Timeout: 5 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := Connect(ctx, c, "test")
	if err == nil || leaked.Load() != 0 || strings.Contains(err.Error(), c.Token) || strings.Contains(err.Error(), remote.URL) {
		t.Fatal("unsafe redirect or diagnostic", err, leaked.Load())
	}
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, c.Token, 401) }))
	defer denied.Close()
	c.Endpoint = denied.URL
	_, err = Connect(ctx, c, "test")
	if err == nil || !strings.Contains(err.Error(), "авторизацию") || strings.Contains(err.Error(), c.Token) {
		t.Fatal("unsafe auth error", err)
	}
	hung := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(200 * time.Millisecond):
		}
	}))
	defer hung.Close()
	c.Endpoint = hung.URL
	short, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	_, err = Connect(short, c, "test")
	if err == nil || !strings.Contains(err.Error(), "время") {
		t.Fatal("deadline not applied", err)
	}
}

func TestRemoteCatalogPaginationAndDuplicateRejection(t *testing.T) {
	var duplicate atomic.Bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message map[string]any
		_ = json.NewDecoder(r.Body).Decode(&message)
		w.Header().Set("Content-Type", "application/json")
		result := map[string]any{}
		switch message["method"] {
		case "server/discover":
			w.WriteHeader(404)
			return
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "synthetic", "version": "1"}}
		case "notifications/initialized":
			w.WriteHeader(202)
			return
		case "tools/list":
			name := "first"
			if p, ok := message["params"].(map[string]any); ok && p["cursor"] == "next" {
				if !duplicate.Load() {
					name = "second"
				}
			} else {
				result["nextCursor"] = "next"
			}
			result["tools"] = []any{map[string]any{"name": name, "inputSchema": map[string]any{"type": "object"}}}
		}
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%v,"result":%s}`, message["id"], mustJSON(result))
	}))
	defer remote.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	session, err := Connect(ctx, Config{Endpoint: remote.URL, Transport: "streamable_http", AuthMode: "none", Timeout: 5 * time.Second}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.Tools(ctx)
	if err != nil || len(tools) != 2 {
		t.Fatal("pagination", tools, err)
	}
	duplicate.Store(true)
	if _, err := session.Tools(ctx); err == nil {
		t.Fatal("duplicate catalog accepted")
	}
}

func mustJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestRemoteConfigurationRejectsSecretsInURLsAndInvalidHeaders(t *testing.T) {
	base := Config{Endpoint: "https://mcp.example.test/mcp", Transport: "streamable_http", AuthMode: "none", Timeout: 60 * time.Second}
	for _, endpoint := range []string{"file:///tmp/tool", "https://user:secret@mcp.example.test/mcp", "https://mcp.example.test/mcp?token=secret", "https://mcp.example.test/mcp#secret"} {
		c := base
		c.Endpoint = endpoint
		if Validate(c) == nil {
			t.Fatal("invalid endpoint accepted", endpoint)
		}
	}
	for _, header := range []string{"Authorization", "Mcp-Session-Id", "X-Key\r\nInjected", ""} {
		c := base
		c.AuthMode, c.Header = "header", header
		if Validate(c) == nil {
			t.Fatal("invalid header accepted")
		}
	}
}
