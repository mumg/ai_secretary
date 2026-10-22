package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLLMUsesSelectedResponseLanguage(t *testing.T) {
	for _, provider := range []string{"ollama", "openai"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			var gotPrompt, gotInput string
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{"general.architecture": "synthetic", "synthetic.context_length": 65536}})
					return
				}
				var payload struct {
					Messages []struct{ Role, Content string } `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Messages) != 2 {
					t.Error("invalid model payload", err)
					return
				}
				calls++
				gotPrompt, gotInput = payload.Messages[0].Content, payload.Messages[1].Content
				if provider == "openai" {
					writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic output"}, "finish_reason": "stop"}}})
				} else {
					writeJSON(w, 200, M{"message": M{"content": "Synthetic output"}})
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL}, "llm_prompt_corrections": M{"message_analysis": "Synthetic purpose correction"}}}, 200)
			for _, tc := range []struct{ language, marker string }{
				{"ru", "Обязательный язык ответа: русский (ru)"},
				{"en", "Required response language: English (en)"},
				{"zh", "必须使用的回答语言：简体中文（zh）"},
			} {
				call(t, s, "PUT", "/api/v1/ui/language", M{"language": tc.language}, 200)
				policyJob(t, s, func(q *request) {
					must(q.analysisValue(AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic analysis instructions", Input: "Synthetic English source with API and JSON identifiers."}))
				})
				if !strings.HasSuffix(gotPrompt, strings.TrimSpace(strings.TrimPrefix(languagePrompt("", tc.language), "\n\n"))) || !strings.Contains(gotPrompt, tc.marker) || !strings.Contains(gotPrompt, "Synthetic purpose correction") {
					t.Fatal("language policy missing or lost precedence after purpose corrections")
				}
				if gotInput != "Synthetic English source with API and JSON identifiers." {
					t.Fatal("source text changed")
				}
			}
			if calls != 3 {
				t.Fatal("language change added model requests", calls)
			}
			call(t, s, "PUT", "/api/v1/ui/language", M{"language": "system"}, 422)
			call(t, s, "PUT", "/api/v1/ui/language", M{}, 422)
			policyJob(t, s, func(q *request) {
				if q.responseLanguage() != "zh" || str(obj(q.settings(), "llm"), "base_url") != upstream.URL {
					t.Fatal("language save replaced other settings")
				}
			})
		})
	}
}

func TestLLMLanguageChangeInvalidatesCheckpoint(t *testing.T) {
	s := testServer(t)
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/show" {
			writeJSON(w, 200, M{"model_info": M{"general.architecture": "synthetic", "synthetic.context_length": 65536}})
			return
		}
		calls++
		writeJSON(w, 200, M{"message": M{"content": "Synthetic checkpoint"}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	id := newID()
	for _, language := range []string{"ru", "ru", "en", "en"} {
		call(t, s, "PUT", "/api/v1/ui/language", M{"language": language}, 200)
		_, err := s.job(context.Background(), func(q *request) bool {
			must(q.analysisValue(AnalysisRequest{Scope: &AnalysisScope{ID: id, Key: "synthetic"}, Purpose: "message_analysis", Prompt: "Synthetic summary", Input: "Synthetic source"}))
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal("wrong-language checkpoint reused or unchanged language invalidated", calls)
	}
}
