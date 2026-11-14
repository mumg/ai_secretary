package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Reproduces the real provider's loss of the JSON boundary when the filename
// regex/large repetition bounds reach its grammar compiler. Exercise the
// actual caller and transport, not just a schema-rewriting helper.
func TestLLMCompatibleGrammarPreventsDrawioCycle(t *testing.T) {
	for _, provider := range []string{"openai_compatible", "ollama"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			var requests atomic.Int32
			decision := M{"action": "batch", "execution_step_id": "create_diagram", "calls": []M{{"tool_id": "synthetic:create_diagram", "arguments": M{"filename": "demo.drawio", "xml": "<mxfile/>"}}}, "finish": M{"action": "verify", "achievements": []string{"Учебная диаграмма сохранена"}}}
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{}})
					return
				}
				requests.Add(1)
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				wire := payload["format"]
				if provider == "openai_compatible" {
					wire = obj(obj(payload, "response_format"), "json_schema")["schema"]
				}
				var incompatible func(any) bool
				incompatible = func(value any) bool {
					switch v := value.(type) {
					case map[string]any:
						if strings.Contains(str(M(v), "pattern"), "[^") || num(M(v), "maxLength") >= 2000 {
							return true
						}
						for _, x := range v {
							if incompatible(x) {
								return true
							}
						}
					case []any:
						for _, x := range v {
							if incompatible(x) {
								return true
							}
						}
					}
					return false
				}
				content := string(workflowJSON(decision))
				if incompatible(wire) {
					content += "\n" + content
				}
				if provider == "openai_compatible" {
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": content}, "finish_reason": "stop"}}}))
				} else {
					writeJSON(w, 200, M{"message": M{"content": content}, "done": true, "done_reason": "stop"})
				}
			}))
			defer model.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": provider, "base_url": model.URL, "model": "synthetic-grammar"}}}, 200)
			full := toolObject(M{"filename": M{"type": "string", "pattern": `^[^/\\]+\.drawio$`}, "xml": M{"type": "string", "maxLength": 2097152}}, "filename")
			policyJob(t, s, func(q *request) {
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Input: M{"pipeline_phase": "execution", "execution_step": M{"id": "create_diagram"}, "tools": []M{{"id": "synthetic:create_diagram", "input_schema": full}}}})
				if err != nil {
					t.Fatal("compatible transport still loops on the drawio filename schema", err)
				}
				if answer["action"] != "batch" || requests.Load() != 1 {
					t.Fatal("decision required format recovery", answer, requests.Load())
				}
			})
			for _, bad := range []M{{"filename": "../demo.drawio"}, {"filename": "demo.txt"}, {"filename": "demo.drawio", "xml": strings.Repeat("x", 2097153)}} {
				if workflowSchemaProblem(full, bad) == "" {
					t.Fatal("exact dispatch contract was weakened")
				}
			}
		})
	}
}

func TestCompatibleGrammarDoesNotRewriteLiteralPayloads(t *testing.T) {
	source := json.RawMessage(`{"type":"object","properties":{"filename":{"type":"string","pattern":"^[^/]+[.]drawio$"},"payload":{"const":{"pattern":"[^x]+","maxLength":5000}},"examples":{"enum":[{"maxLength":5000,"pattern":".*"}]}},"required":["filename"]}`)
	var adapted M
	check(json.Unmarshal(ollamaGrammarSchema(source), &adapted))
	fields := obj(adapted, "properties")
	if obj(fields, "filename")["pattern"] != nil {
		t.Fatal("incompatible schema pattern remains")
	}
	literal := obj(obj(fields, "payload"), "const")
	if literal["pattern"] != "[^x]+" || num(literal, "maxLength") != 5000 {
		t.Fatal("literal const data was modified", literal)
	}
	items := workflowRecords(obj(fields, "examples")["enum"])
	if len(items) != 1 || items[0]["pattern"] != ".*" || num(items[0], "maxLength") != 5000 {
		t.Fatal("literal enum data was modified", items)
	}
}
