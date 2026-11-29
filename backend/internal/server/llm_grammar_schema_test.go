package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestCompatibleGrammarForOfficeSlideReplacement(t *testing.T) {
	var tools []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/office/tools.json")), &tools))
	tool := chatCatalogTool(tools, "put_presentation_slide")
	contract := obj(tool, "input_schema")
	if len(contract) == 0 {
		t.Fatal("Office slide replacement contract is missing")
	}
	schema, _ := chatAgentUnboundSchema(tool, M{"resource_id": "00000000-0000-4000-8000-000000000001", "slide_number": 1})
	source := generationSchema("ChatAgentArguments", M{"arguments_schema": schema})
	var wire M
	check(json.Unmarshal(ollamaGrammarSchema(source), &wire))
	properties := obj(wire, "properties")
	arguments := obj(obj(properties, "arguments"), "properties")
	slide := obj(obj(arguments, "slide"), "properties")
	id := obj(slide, "id")
	if str(id, "pattern") != "^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$" || id["maxLength"] != nil {
		t.Fatalf("slide ID still requires an incompatible grammar or lost its pattern: %v", id)
	}
	if num(obj(slide, "title"), "maxLength") != 500 || num(obj(arguments, "slide_revision"), "minimum") != 1 {
		t.Fatal("unrelated length or numeric bounds were removed")
	}
	var vllmWire M
	check(json.Unmarshal(vllmGrammarSchema(source), &vllmWire))
	vllmArgs := obj(obj(obj(vllmWire, "properties"), "arguments"), "properties")
	vllmSlide := obj(obj(vllmArgs, "slide"), "properties")
	vllmID := obj(vllmSlide, "id")
	if vllmID["type"] != "string" || vllmID["pattern"] != nil || vllmID["maxLength"] != nil ||
		len(workflowRecords(obj(obj(vllmSlide, "blocks"), "items")["anyOf"])) != 5 {
		t.Fatal("vLLM grammar lost block variants or retained conflicting constraints")
	}
	originalID := obj(obj(obj(obj(contract, "properties"), "slide"), "properties"), "id")
	if num(originalID, "maxLength") != 80 {
		t.Fatal("Office lost its original length check")
	}
	args := M{"resource_id": "00000000-0000-4000-8000-000000000001", "slide_number": 1, "slide_revision": 1,
		"slide": M{"id": strings.Repeat("a", 80), "notes": "", "blocks": []M{{"type": "text", "text": "Учебный слайд", "box": []float64{1, 1, 8, 2}}}}}
	if problem := workflowSchemaProblem(contract, args); problem != "" {
		t.Fatalf("valid slide replacement failed runtime validation: %s", problem)
	}
	for _, invalid := range []string{strings.Repeat("a", 81), "."} {
		obj(args, "slide")["id"] = invalid
		if problem := workflowSchemaProblem(contract, args); !strings.Contains(problem, "/slide/id") {
			t.Fatalf("invalid slide ID was not rejected at /slide/id: %q", problem)
		}
	}
}

func TestOllamaChatGrammarKeepsServerStringLimits(t *testing.T) {
	for _, oversized := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "oversized"}[oversized], func(t *testing.T) {
			s := testServer(t)
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/show" {
					writeJSON(w, 200, M{"model_info": M{}})
					return
				}
				var payload M
				check(json.NewDecoder(r.Body).Decode(&payload))
				// Replay the actual model-server failure on the offending wire schema.
				var bounded func(any) bool
				bounded = func(value any) bool {
					switch v := value.(type) {
					case map[string]any:
						if num(M(v), "maxLength") >= 2000 {
							return true
						}
						for _, item := range v {
							if bounded(item) {
								return true
							}
						}
					case []any:
						for _, item := range v {
							if bounded(item) {
								return true
							}
						}
					}
					return false
				}
				if bounded(payload["format"]) {
					writeJSON(w, 200, M{"error": `{"error":{"code":400,"message":"Failed to initialize samplers: failed to parse grammar","type":"invalid_request_error"}}`})
					return
				}
				var format M
				check(json.Unmarshal(workflowJSON(payload["format"]), &format))
				if len(workflowRecords(format["anyOf"])) != 4 {
					t.Error("action union was removed from the wire")
				}
				goal := "Ответить учебным словом"
				if oversized {
					goal = strings.Repeat("я", 4001)
				}
				content := string(workflowJSON(M{"understanding": M{"goal": goal, "completion_criteria": []string{"Ответ подготовлен"}, "scope": []string{}}, "plan": []string{}, "current_step": "Отвечаю", "action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Ответ подготовлен"}}))
				writeJSON(w, 200, M{"message": M{"content": content}, "done": true})
			}))
			t.Cleanup(model.Close)
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": model.URL, "model": "synthetic-grammar"}}}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				result, e := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolStart", Prompt: "Ответь по схеме", Input: M{"user_request": "Ответь: Готово.", "tools": []M{{"id": "core.application.capabilities"}}}})
				if oversized {
					if e == nil || !strings.Contains(e.Error(), "не соответствует схеме") {
						t.Errorf("server accepted oversized model output or failed before validating it: %v", e)
					}
				} else if e != nil || result["answer"] != "Готово." {
					t.Errorf("chat planner grammar failed: %v", e)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOllamaGrammarSchemaPreservesOrderAndOtherConstraints(t *testing.T) {
	source := json.RawMessage(`{"type":"object","properties":{"goal":{"type":"string","minLength":1,"maxLength":4000,"description":"literal maxLength:4000"},"short":{"type":"string","maxLength":1999},"items":{"type":"array","maxItems":8,"items":{"type":"string","maxLength":2000}}},"required":["goal"],"additionalProperties":false}`)
	actual := string(ollamaGrammarSchema(source))
	wanted := `{"type":"object","properties":{"goal":{"type":"string","minLength":1,"description":"literal maxLength:4000"},"short":{"type":"string","maxLength":1999},"items":{"type":"array","maxItems":8,"items":{"type":"string"}}},"required":["goal"],"additionalProperties":false}`
	if actual != wanted {
		t.Fatal("wire adaptation reordered fields or changed unrelated constraints", actual)
	}
	unchanged := json.RawMessage(`{ "type": "string", "maxLength": 1999 }`)
	if string(ollamaGrammarSchema(unchanged)) != string(unchanged) {
		t.Fatal("compatible schema was rewritten")
	}
}

func TestCompatibleGrammarPreservesSkillSelectionUniquenessInValidation(t *testing.T) {
	const name = "ChatSkillSelection"
	source := generationSchema(name, M{"candidates": []M{{"id": "example-skill"}}})
	wire := ollamaGrammarSchema(source)
	var schema M
	check(json.Unmarshal(wire, &schema))
	ids := obj(obj(schema, "properties"), "skill_ids")
	values, _ := obj(ids, "items")["enum"].([]any)
	if !strings.Contains(string(source), `"uniqueItems":true`) || ids["uniqueItems"] != nil ||
		len(values) != 1 || values[0] != "example-skill" {
		t.Fatalf("unexpected skill selection wire schema: %s", wire)
	}
	if _, err := parseLLMContent(`{"skill_ids":["example-skill","example-skill"]}`, name); err == nil {
		t.Fatal("duplicate skill IDs passed runtime validation")
	}
	if _, err := parseLLMContent(`{"skill_ids":["example-skill"]}`, name); err != nil {
		t.Fatalf("valid skill selection rejected: %v", err)
	}
}
