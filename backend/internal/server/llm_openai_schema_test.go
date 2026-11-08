package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIProgramSchemaEnvelope(t *testing.T) {
	for _, phase := range []string{"planning", "execution", "assessment"} {
		name := "ChatProgramPlan"
		input := M{"pipeline_phase": phase}
		if phase != "planning" {
			input["execution_plan"] = syntheticChatExecutionState()
		}
		if phase == "assessment" {
			name = "ChatProgramFinal"
		}
		raw := generationSchema(name, input)
		wire, wrapped := openAIResponseSchema(raw)
		var schema M
		check(json.Unmarshal(wire, &schema))
		if !wrapped || schema["type"] != "object" || schema["anyOf"] != nil {
			t.Fatal("OpenAI receives a forbidden root composition", phase)
		}
		var original M
		check(json.Unmarshal(raw, &original))
		if hash(obj(obj(schema, "properties"), "response")) != hash(original) {
			t.Fatal("wrapping weakened the program contract", phase)
		}
	}
	raw := json.RawMessage(`{"type":"object","properties":{"answer":{"type":"string"}}}`)
	if same, wrapped := openAIResponseSchema(raw); wrapped || string(same) != string(raw) {
		t.Fatal("ordinary schema changed")
	}
	refs := json.RawMessage(`{"anyOf":[{"$ref":"#/$defs/decision"}],"$defs":{"decision":{"type":"object"}}}`)
	wire, _ := openAIResponseSchema(refs)
	if !strings.Contains(string(wire), `"$ref":"#/properties/response/$defs/decision"`) {
		t.Fatal("local reference was not relocated")
	}
	for _, bad := range []string{`{}`, `{"response":null}`, `{"response":{"action":"program"}}`, `{"response":{"action":"answer"},"extra":true}`} {
		if _, err := parseOpenAIResponse(bad, "ChatProgramPlan"); err == nil {
			t.Fatal("invalid envelope or inner contract accepted", bad)
		}
	}
	inner := `{"summary":"Готовлю план","arguments":{"summary":"Private tool data"}}`
	envelope := ` { "response" : ` + inner + ` } `
	last := ""
	for i := 0; i <= len(envelope); i++ {
		prefix := openAIResponseProgress(envelope[:i])
		if !strings.HasPrefix(prefix, last) || !strings.HasPrefix(inner, prefix) {
			t.Fatal("progress lost monotonicity or leaked the wrapper", i, prefix)
		}
		last = prefix
	}
	if last != inner || chatPublicDecisionProgress(last) != "Готовлю план" {
		t.Fatal("public progress lost during unwrapping")
	}
}

func TestOpenAIProgramEnvelopeTransport(t *testing.T) {
	for _, streaming := range []bool{true, false} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			s := testServer(t)
			decision := M{"action": "plan", "understanding": syntheticChatProgram()["understanding"], "execution_plan": syntheticChatExecutionState()["steps"]}
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					writeJSON(w, 200, M{"data": []M{{"id": "synthetic-openai"}}})
					return
				}
				var body M
				check(json.NewDecoder(r.Body).Decode(&body))
				wire := obj(obj(body, "response_format"), "json_schema")
				schema := obj(wire, "schema")
				if schema["type"] != "object" || schema["anyOf"] != nil || obj(obj(schema, "properties"), "response")["anyOf"] == nil {
					t.Error("transport sent a root union or lost the decision branches")
					w.WriteHeader(400)
					return
				}
				content := string(workflowJSON(M{"response": decision}))
				if !streaming {
					writeJSON(w, 200, M{"choices": []M{{"message": M{"content": content}, "finish_reason": "stop"}}})
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				for _, part := range []string{content[:8], content[8:19], content[19:]} {
					fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": part}}}}))
				}
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL, "model": "synthetic-openai"}}, "llm_api_key": "synthetic-test-key"}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				var progress strings.Builder
				result, err := q.llm("Assess the goal and plan if needed", M{"pipeline_phase": "planning"}, "ChatProgramPlan", func(part string) { progress.WriteString(part) })
				if err != nil || hash(result) != hash(decision) {
					t.Error("wrapped decision failed to reach the executor", err)
				}
				if streaming && progress.String() != string(workflowJSON(decision)) {
					t.Error("stream callback received wrapper or lost decision content")
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProgramDecisionWithoutDisplayStep(t *testing.T) {
	decision := syntheticChatProgram()
	decision["execution_step_id"] = "synthetic_batch"
	delete(decision, "current_step")
	for _, name := range []string{"ChatProgramPlan", "ChatProgramFinal"} {
		var schema M
		check(json.Unmarshal(generationSchema(name, M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState()}), &schema))
		if problem := workflowSchemaProblem(schema, decision); problem != "" {
			t.Fatal("display-only field blocks a program bound to the accepted step", name, problem)
		}
		wrapped := string(workflowJSON(M{"response": decision}))
		if _, err := parseOpenAIResponse(wrapped, name); err != nil {
			t.Fatal("transport rejects the program without a redundant step title", name, err)
		}
		invalid := workflowClone(decision)
		delete(invalid, "assertions")
		if _, err := parseOpenAIResponse(string(workflowJSON(M{"response": invalid})), name); err == nil {
			t.Fatal("required execution checks were weakened", name)
		}
	}
}
