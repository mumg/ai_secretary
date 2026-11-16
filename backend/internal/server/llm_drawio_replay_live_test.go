//go:build live_llm

package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

// Resume at a captured model call, not at chat intent/planning. The first
// request retains the captured system prompt and factual input. Only the
// production transport adapter changes the problematic wire grammar.
func TestLiveHeadlessDrawioStepReplay(t *testing.T) {
	path := os.Getenv("LIVE_LLM_REPLAY_FILE")
	if path == "" {
		t.Fatal("set LIVE_LLM_REPLAY_FILE to the captured wire request")
	}
	var captured, input M
	raw := must(os.ReadFile(path))
	check(json.Unmarshal(raw, &captured))
	var exact struct {
		ResponseFormat struct {
			JSONSchema struct {
				Schema json.RawMessage `json:"schema"`
			} `json:"json_schema"`
		} `json:"response_format"`
	}
	check(json.Unmarshal(raw, &exact))
	prompt := ""
	for _, message := range workflowRecords(captured["messages"]) {
		switch str(message, "role") {
		case "system":
			prompt = str(message, "content")
		case "user":
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	if prompt == "" || str(obj(input, "execution_step"), "id") == "" {
		t.Fatal("capture must contain an executing plan step")
	}
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", str(input, "user_request"), false)
	session := str(turn, "session_id")
	observations := workflowRecords(input["observations"])
	created, shown := 0, false
	fileID := ""
	for batch := 0; batch < 4 && !shown; batch++ {
		var decision M
		policyJob(t, s, func(q *request) {
			payload := workflowClone(captured)
			wireSchema := exact.ResponseFormat.JSONSchema.Schema
			if batch > 0 {
				// Subsequent calls include actual tool outputs; no intent or
				// task snapshot is rebuilt from a different database row.
				payload["messages"] = []M{{"role": "system", "content": prompt}, {"role": "user", "content": must(llmUserContent(input))}}
				wireSchema = (&chatModelReferences{}).schema(generationSchema("ChatStepPlan", input))
			}
			obj(obj(payload, "response_format"), "json_schema")["schema"] = grammarPropertyOrder(ollamaGrammarSchema(wireSchema))
			decision = replayCapturedLLM(t, q, payload)
			journeyArtifact(t, fmt.Sprintf("replay-batch-%d", batch), M{"input": input, "decision": decision})
			var schema M
			check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
			if problem := workflowSchemaProblem(schema, decision); problem != "" {
				t.Fatal("invalid dynamic decision", problem)
			}
			if decision["action"] != "batch" || decision["execution_step_id"] != obj(input, "execution_step")["id"] {
				t.Fatal("replay restarted planning instead of continuing the captured step", decision)
			}
		})
		calls := workflowRecords(decision["calls"])
		if len(calls) == 0 {
			t.Fatal("replay did not propose a concrete call", decision)
		}
		for _, call := range calls {
			id := str(call, "tool_id")
			switch id {
			case "drawio:create_drawio":
				created++
				if created > 1 {
					t.Fatal("model recreated an already saved diagram")
				}
			case "drawio:preview_drawio", "drawio:inspect_drawio", "core.tools.search":
			default:
				t.Fatalf("unexpected replay side effect/tool: %s", id)
			}
			// The production workflow validator enforces the complete tool
			// schema before dispatch, including the relaxed wire-only limits.
			run := previewRun(t, s, turn, id, obj(call, "arguments"))
			result := waitEditorTestRun(t, s, run)
			if id == "drawio:create_drawio" {
				fileID = str(result, "id")
			}
			observations = append(observations, M{"run_id": run, "tool_id": id, "status": "COMPLETED", "arguments": call["arguments"], "result": result, "execution_step_id": obj(input, "execution_step")["id"]})
			if id == "core.tools.search" {
				input["tools"] = chatMergeTools(workflowRecords(result["items"]), workflowRecords(input["tools"]), 32)
			}
			if id == "drawio:preview_drawio" {
				if !validUUID(str(result, "preview_id")) {
					t.Fatal("preview call produced no real preview", result)
				}
				shown = true
			}
		}
		input["observations"] = observations
		input["batch_continuation"] = M{"instruction": obj(decision, "finish")["instruction"], "previous_runs": observations}
		policyJob(t, s, func(q *request) { input["current_previews"] = q.chatPreviewContext(turn) })
	}
	if !shown || created != 1 {
		t.Fatal("captured step never created and displayed the diagram")
	}
	assertHeadlessDrawioPreview(t, s, session)
	inspection := waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": fileID}))
	var graph M
	check(json.Unmarshal([]byte(str(inspection, "text")), &graph))
	vertices, edges := []string{}, []string{}
	for _, cell := range workflowRecords(graph["cells"]) {
		if str(cell, "id") == "0" || str(cell, "id") == "1" {
			continue
		}
		if str(cell, "source") != "" || str(cell, "target") != "" {
			edges = append(edges, str(cell, "label"))
			continue
		}
		vertices = append(vertices, str(cell, "label"))
		style := strings.ToLower(str(cell, "style"))
		if strings.Contains(style, "fontcolor=#ffffff") && strings.Contains(style, "verticallabelposition=bottom") {
			t.Fatal("white node labels placed outside shapes on the white fixture page")
		}
	}
	if len(vertices) != 3 || len(edges) != 2 {
		t.Fatal("wrong diagram structure", vertices, edges)
	}
	for _, label := range []string{"Покупатель", "Учебный магазин", "Платёжный шлюз"} {
		if !strings.Contains(strings.Join(vertices, " "), label) {
			t.Fatal("missing diagram label", label, vertices)
		}
	}
	for _, label := range []string{"оформляет заказ", "запрашивает оплату"} {
		if !strings.Contains(strings.ToLower(strings.Join(edges, " ")), label) {
			t.Fatal("missing edge label", label, edges)
		}
	}
	journeyArtifact(t, "replay-diagram", graph)
	policyJob(t, s, func(q *request) {
		agent := M{"execution_plan": input["execution_plan"], "observations": observations, "understanding": input["understanding"]}
		batch := M{"step_id": obj(input, "execution_step")["id"], "finish": M{"achievements": []string{str(obj(input, "execution_step"), "expected_result")}}}
		checks, verified := q.chatVerifyBatchAchievements(agent, turn, batch)
		journeyArtifact(t, "replay-result", M{"resumed_step": input["execution_step"], "created": created, "preview_rendered": shown, "checks": checks, "verified": verified, "observations": observations})
		if !verified {
			t.Fatal("actual tool results did not satisfy the captured step", checks)
		}
	})
}

// Direct transport replay deliberately bypasses chatLLMInput: that function
// rebuilds snapshots and adds instructions, changing the failing request.
func replayCapturedLLM(t *testing.T, q *request, payload M) M {
	t.Helper()
	cfg := q.llmRoute("chat_program_step")
	endpoint := openAIBaseURL(strings.TrimRight(str(cfg, "base_url"), "/")) + "/chat/completions"
	req := must(http.NewRequestWithContext(t.Context(), "POST", endpoint, bytes.NewReader(workflowJSON(payload))))
	req.Header.Set("Content-Type", "application/json")
	if key := str(cfg, "api_key"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("direct replay transport failed: %T", err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("direct replay HTTP %d", response.StatusCode)
	}
	var content, generated strings.Builder
	var boundary llmJSONStream
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	finished := false
	checked := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if line == "[DONE]" {
			finished = true
			break
		}
		var event M
		check(json.Unmarshal([]byte(line), &event))
		if event["error"] != nil {
			t.Fatal("provider rejected direct replay")
		}
		for _, choice := range workflowRecords(event["choices"]) {
			delta := obj(choice, "delta")
			text := str(delta, "content")
			content.WriteString(text)
			generated.WriteString(str(delta, "reasoning_content"))
			generated.WriteString(text)
			if !boundary.feed(text) {
				t.Fatal("direct replay continued after its JSON decision")
			}
		}
		if generated.Len()-checked >= 256 {
			checked = generated.Len()
			if repeatingLLMOutput(generated.String()) {
				t.Fatal("direct replay repeated within one response")
			}
		}
	}
	if scanner.Err() != nil || !finished {
		t.Fatal("direct replay stream did not finish")
	}
	decision, err := parseLLMContent(content.String(), "ChatStepPlan")
	if err != nil {
		t.Fatal("direct replay returned an invalid decision", err)
	}
	return decision
}
