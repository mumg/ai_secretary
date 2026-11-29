package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The window of a remote server belongs to that server. A compatible server
// reports it in its model list (vLLM: max_model_len, llama.cpp server:
// meta.n_ctx_train, LM Studio: max_context_length). With it the planner packs
// every decision to the window from the start. Without it the budget followed
// the input: in the installed application one request grew to 774 thousand
// estimated tokens, the server refused twice, and the request failed.
// The windows are learned by the chat processor's maintenance loop, ahead of
// the decisions that pack to them. A lookup on the path of a decision would
// send a model list request before the first chat of every connection and
// wait for its answer.
const llmServerWindowRefresh = 10 * time.Minute

var llmServerWindowChecked sync.Map // budget key → time of the last lookup

// llmServerWindow is the context window a model list entry reports.
func llmServerWindow(item M) int {
	for _, field := range []string{"max_model_len", "context_length", "max_context_length", "context_window", "n_ctx_train", "n_ctx"} {
		if n := int(num(item, field)); n >= 4096 && n <= 1<<24 {
			return n
		}
	}
	if n := int(num(obj(item, "meta"), "n_ctx_train")); n >= 4096 && n <= 1<<24 {
		return n
	}
	return 0
}

// learnLLMServerWindow reads the window of the connection's model from the
// server once per refresh interval: a server may load another model under the
// same name. Nothing is learned from managed runners, hosted APIs, servers
// that do not report a window, or a failing lookup. A budget learned from an
// actual refusal is the tighter fact and is kept.
func (s *Server) learnLLMServerWindow(ctx context.Context, cfg M) {
	provider := str(cfg, "provider")
	if builtinLLMProvider(provider) || provider == "openai" || str(cfg, "connection_error") != "" {
		return
	}
	// A number set for the connection is the fact to pack to.
	if int(num(cfg, "server_context_length")) >= 4096 {
		return
	}
	key := llmBudgetKey(cfg)
	if checked, ok := llmServerWindowChecked.Load(key); ok && time.Since(checked.(time.Time)) < llmServerWindowRefresh {
		return
	}
	llmServerWindowChecked.Store(key, time.Now())
	// A halved guess after a refusal is not a window to refresh. A window the
	// refusal named exactly is as good as the model list and is refreshed with it.
	if cached, ok := s.llmChatBudgets.Load(key); ok && str(cached.(M), "source") == "provider_refusal" && !boolean(cached.(M), "known") {
		return
	}
	endpoint, err := modelListURL(provider, str(cfg, "base_url"))
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return
	}
	if key := str(cfg, "api_key"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 {
		return
	}
	var body M
	if json.Unmarshal(data, &body) != nil {
		return
	}
	field, id := "models", "name"
	if openAICompatible(provider) {
		field, id = "data", "id"
	}
	window, first := 0, 0
	for _, item := range workflowRecords(body[field]) {
		reported := llmServerWindow(item)
		if reported == 0 {
			continue
		}
		if first == 0 {
			first = reported
		}
		if strings.EqualFold(strings.TrimSpace(str(item, id)), strings.TrimSpace(str(cfg, "model"))) {
			window = reported
			break
		}
	}
	if window == 0 {
		window = first
	}
	if window == 0 {
		return
	}
	s.llmChatBudgets.Store(key, M{"budget": window, "source": "server_metadata", "known": true})
}

// processChatServerWindows runs with the chat processor's maintenance loops.
// Every connection a decision can be routed to is read once per refresh
// interval, whichever of them the next request uses.
func (s *Server) processChatServerWindows(ctx context.Context) bool {
	var configs []M
	if _, err := s.job(ctx, func(q *request) bool {
		if !q.processingPaused() {
			configs = q.externalLLMConfigs()
		}
		return false
	}); err != nil {
		return false
	}
	for _, cfg := range configs {
		s.learnLLMServerWindow(ctx, cfg)
	}
	return false
}

// externalLLMConfigs is the default configuration and every enabled
// connection: each request type resolves exactly one of them.
func (q *request) externalLLMConfigs() []M {
	configs := []M{q.llmConfig()}
	for _, row := range q.rows("SELECT id FROM llm_connections WHERE enabled ORDER BY id") {
		if cfg, err := q.llmConnection(str(row, "id")); err == nil {
			configs = append(configs, cfg)
		}
	}
	return configs
}
