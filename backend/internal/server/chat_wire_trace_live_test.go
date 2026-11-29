//go:build live_llm

package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Explicitly enabled only for isolated synthetic live tests. Never record
// authorization headers or touch the installed application's connection.
func liveLLMWireTrace(t *testing.T, s *Server) {
	t.Helper()
	directory := os.Getenv("LIVE_LLM_TRACE_DIR")
	if directory == "" {
		return
	}
	directory = filepath.Join(directory, strings.ReplaceAll(t.Name(), "/", "_"))
	check(os.MkdirAll(directory, 0700))
	var cfg M
	policyJob(t, s, func(q *request) { cfg = q.llmRoute("chat_tools") })
	target := must(url.Parse(str(cfg, "base_url")))
	basePath := target.EscapedPath()
	target.Path, target.RawPath = "", ""
	proxy := httputil.NewSingleHostReverseProxy(target)
	direct := proxy.Director
	type traceKey struct{}
	var sequence atomic.Uint32
	proxy.Director = func(r *http.Request) {
		index := sequence.Add(1)
		var body []byte
		if r.Body != nil {
			body = must(io.ReadAll(r.Body))
			check(r.Body.Close())
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		check(os.WriteFile(filepath.Join(directory, fmt.Sprintf("%03d-request.json", index)), body, 0600))
		*r = *r.WithContext(context.WithValue(r.Context(), traceKey{}, index))
		direct(r)
		r.Host = target.Host
	}
	proxy.ModifyResponse = func(r *http.Response) error {
		index, _ := r.Request.Context().Value(traceKey{}).(uint32)
		file, err := os.OpenFile(filepath.Join(directory, fmt.Sprintf("%03d-response.txt", index)), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
		if err != nil {
			return err
		}
		r.Body = &liveTraceResponse{ReadCloser: r.Body, file: file}
		return nil
	}
	endpoint := httptest.NewServer(proxy)
	t.Cleanup(endpoint.Close)
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE llm_connections SET base_url=$1 WHERE enabled", endpoint.URL+basePath)
	})
	// The budget of a model is keyed by its address: the window learned for the
	// server's own address does not cover the proxy. Learn it again through the
	// proxy, or every traced decision runs with an unknown window.
	s.processChatServerWindows(t.Context())
}

type liveTraceResponse struct {
	io.ReadCloser
	file *os.File
}

func (r *liveTraceResponse) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		if _, writeErr := r.file.Write(p[:n]); writeErr != nil {
			return n, writeErr
		}
	}
	return n, err
}

func (r *liveTraceResponse) Close() error {
	err := r.ReadCloser.Close()
	if fileErr := r.file.Close(); err == nil {
		err = fileErr
	}
	return err
}
