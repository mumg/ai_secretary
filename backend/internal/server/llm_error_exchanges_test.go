package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLLMErrorExchangeSurvivesRollback(t *testing.T) {
	for _, provider := range []string{"openai", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			const key = "synthetic-llm-credential"
			const source = "Synthetic original source <script>alert(1)</script>"
			var sent M
			raw := `{"message":{"content":"not valid structured content"},"synthetic":"` + key + `"}`
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{"general.architecture": "synthetic", "synthetic.context_length": 65536}})
					return
				}
				if r.Header.Get("Authorization") != "Bearer "+key {
					t.Error("provider credential missing")
				}
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
					t.Error(err)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, raw)
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": upstream.URL}}, "llm_api_key": key}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				_, err := q.analysisValue(AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic summary instructions", Input: source, Schema: "AnalysisResult"})
				if err == nil {
					t.Error("invalid model output was accepted")
				}
				panic(errors.New("synthetic processing rollback"))
			})
			if err == nil {
				t.Fatal("transaction did not roll back")
			}
			list := call(t, s, "GET", "/api/v1/system/llm-errors", nil, 200).(map[string]any)
			items := list["items"].([]any)
			if len(items) != 1 {
				t.Fatal("failed exchange was lost or duplicated", len(items))
			}
			item := M(items[0].(map[string]any))
			if item["exchange"] != nil {
				t.Fatal("large response leaked into list")
			}
			detail := M(call(t, s, "GET", fmt.Sprintf("/api/v1/system/llm-errors/%.0f", num(item, "id")), nil, 200).(map[string]any))
			x := obj(detail, "exchange")
			if !boolean(x, "request_sent") || num(x, "http_status") != 200 || !strings.Contains(str(x, "response"), "not valid structured content") {
				t.Fatal("request/response not preserved")
			}
			if hash(x["request"]) != hash(sent) {
				t.Fatal("request differs from actual provider payload")
			}
			if strings.Contains(string(workflowJSON(detail)), key) {
				t.Fatal("credential leaked into saved exchange")
			}
			messages := obj(x, "request")["messages"].([]any)
			if str(M(messages[1].(map[string]any)), "content") != source {
				t.Fatal("source disappeared")
			}
			policyJob(t, s, func(q *request) {
				rows := q.llmRecent()
				if len(rows) != 1 || !boolean(rows[0], "has_error_exchange") {
					t.Fatal("status cannot open saved error")
				}
			})
		})
	}
}

func TestLLMErrorExchangeRecordsHTTPRetryAndPartialStream(t *testing.T) {
	for _, kind := range []string{"retry", "stream", "http504", "binary"} {
		t.Run(kind, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			raw := ""
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch kind {
				case "retry":
					if calls == 1 {
						w.WriteHeader(500)
						fmt.Fprint(w, "Synthetic temporary gateway failure")
						return
					}
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, `{"choices":[{"message":{"content":"Synthetic success"},"finish_reason":"stop"}]}`)
				case "stream":
					raw = "data: {\"choices\":[{\"delta\":{\"content\":\"Synthetic partial reply\"}}]}\n\ndata: malformed\n\n"
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, raw)
				case "http504":
					w.WriteHeader(504)
					raw = "Synthetic upstream timeout body"
					fmt.Fprint(w, raw)
				case "binary":
					w.Header().Set("Content-Type", "application/json")
					raw = string([]byte{'{', 0, 255, '}'})
					_, _ = w.Write([]byte(raw))
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL}}}, 200)
			var analysisErr error
			policyJob(t, s, func(q *request) {
				_, analysisErr = q.analysisValue(AnalysisRequest{Purpose: "message_analysis", Prompt: "Synthetic prompt", Input: "Synthetic input"})
			})
			if (kind == "retry") != (analysisErr == nil) {
				t.Fatal("unexpected final outcome", analysisErr)
			}
			policyJob(t, s, func(q *request) {
				rows := q.rows("SELECT * FROM llm_error_exchanges")
				if len(rows) != 1 {
					t.Fatal("failed HTTP attempt not retained separately", len(rows))
				}
				x := obj(rows[0], "exchange")
				switch kind {
				case "retry":
					if num(x, "http_status") != 500 || str(x, "response") != "Synthetic temporary gateway failure" || calls != 2 {
						t.Fatal("recovered HTTP error lost", x, calls)
					}
				case "stream":
					if str(x, "response") != raw || str(x, "output") != "Synthetic partial reply" {
						t.Fatal("partial stream lost")
					}
				case "http504":
					if str(x, "response") != raw || calls != 1 {
						t.Fatal("gateway timeout body lost or retried")
					}
				case "binary":
					if str(x, "response_base64") == "" || boolean(x, "response_utf8_valid") {
						t.Fatal("invalid bytes lost")
					}
				}
			})
		})
	}
}

func TestLLMSuccessDoesNotCreateErrorRecording(t *testing.T) {
	s := testServer(t)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Synthetic successful reply"}}]}`)
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL}}}, 200)
	policyJob(t, s, func(q *request) {
		must(q.analysisValue(AnalysisRequest{Purpose: "chat_conversation", Input: "Synthetic question"}))
	})
	if policyCount(t, s, "llm_error_exchanges") != 0 {
		t.Fatal("successful exchange was persisted")
	}
}

func TestLLMErrorCaptureLimitAndRetention(t *testing.T) {
	s := testServer(t)
	c := &llmErrorCapture{server: s, cfg: M{"model": "synthetic"}, call: AnalysisRequest{Purpose: "message_analysis"}, request: M{"messages": []M{{"content": "Synthetic source"}}}}
	c.start(1)
	c.sent = true
	c.write([]byte(strings.Repeat("x", llmErrorResponseLimit+17)))
	c.save("invalid_response", "Synthetic failure", "")
	policyJob(t, s, func(q *request) {
		x := obj(q.one("SELECT * FROM llm_error_exchanges"), "exchange")
		if !boolean(x, "response_truncated") || len(str(x, "response")) != llmErrorResponseLimit || num(x, "response_bytes") != llmErrorResponseLimit+17 {
			t.Fatal("capture truncation hidden")
		}
		q.exec("UPDATE llm_error_exchanges SET created_at=$1", time.Now().Add(-91*24*time.Hour))
	})
	c.start(2)
	c.sent = true
	c.save("http_error", "Synthetic second failure", "")
	if policyCount(t, s, "llm_error_exchanges") != 1 {
		t.Fatal("retention did not remove old capture")
	}
}

func TestChatRejectedDiagnosticCallRetainsModelExchange(t *testing.T) {
	s := testServer(t)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return M{"action": "call", "tool_id": "core.system.diagnose", "arguments": M{"action": "check"}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Проверь состояние учебной системы"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 20)
	policyJob(t, s, func(q *request) {
		rows := q.rows(`SELECT e.exchange, a.details FROM chat_activity a JOIN llm_error_exchanges e
 ON e.id=(a.details->>'llm_exchange_id')::bigint
 WHERE a.request_id=$1 AND a.kind='batch_rejected' AND e.outcome='tool_call_rejected' ORDER BY a.id`, turn["id"])
		if len(rows) == 0 {
			t.Fatal("tool rejection missing from execution history or LLM error journal")
		}
		x := obj(rows[0], "exchange")
		d := obj(x, "dispatch")
		var grammar M
		wire := obj(obj(obj(x, "request"), "response_format"), "json_schema")
		if num(x, "http_status") != 200 || !strings.Contains(str(x, "output"), "check") ||
			json.Unmarshal([]byte(str(d, "wire_schema_json")), &grammar) != nil || len(grammar) == 0 || hash(grammar) != hash(wire["schema"]) {
			t.Fatal("wire decision, grammar or HTTP status lost")
		}
		rejected := workflowRecords(d["rejected_calls"])
		if d["chat_request_id"] != turn["id"] || len(rejected) != 1 || obj(rejected[0], "arguments")["action"] != "check" ||
			!strings.Contains(str(rejected[0], "error"), "check_id") || len(obj(rejected[0], "input_schema")) == 0 {
			t.Fatal("dispatch evidence missing or attributed to a different turn")
		}
	})
}

func TestChatWireVerdictUsesOriginalDiscriminatedUnion(t *testing.T) {
	grammar := `{"type":"object","allOf":[{"anyOf":[{"properties":{"action":{"const":"list"}},"required":["action"]},{"properties":{"action":{"const":"stop"}},"required":["action","job_id"]}]}]}`
	for _, tc := range []struct{ schema, output, want string }{
		{grammar, `{"action":"stop"}`, "wire_schema_violation"},
		{grammar, `{"action":"list"}`, "wire_schema_valid"},
		{grammar, `{"action":"stop","job_id":"example"}`, "wire_schema_valid"},
		{grammar, `prefix {"action":"list"}`, "invalid_json"},
		{grammar, "", "missing_evidence"},
		{`{"$ref":"urn:missing"}`, `{}`, "schema_unavailable"},
	} {
		if got := chatWireVerdict(tc.schema, tc.output); got != tc.want {
			t.Errorf("chatWireVerdict(%q, %q) = %q, want %q", tc.schema, tc.output, got, tc.want)
		}
	}
}
