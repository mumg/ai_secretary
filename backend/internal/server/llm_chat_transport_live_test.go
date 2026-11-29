//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveInferenceChatAPIs(t *testing.T) {
	profiles := os.Getenv("LIVE_INFERENCE_PROFILES")
	if profiles == "" {
		t.Skip("set LIVE_INFERENCE_PROFILES to a private directory with inference profiles")
	}
	for _, provider := range []string{"ollama", "vllm", "llama_cpp_external"} {
		t.Run(provider, func(t *testing.T) {
			t.Setenv("LIVE_LLM_CONFIG_FILE", filepath.Join(profiles, provider+".json"))
			s := liveConnectionServer(t)
			_, err := s.job(t.Context(), func(q *request) bool {
				cfg := q.llmConfig()
				if str(cfg, "provider") != provider {
					t.Error("wrong provider in live profile")
					return false
				}
				if q.llmStatus()["status"] != "OK" {
					t.Error("model discovery did not confirm the configured model")
				}
				var streamed strings.Builder
				plain, err := q.llm("Reply with exactly: READY", "Repeat the word READY.", "", func(part string) { streamed.WriteString(part) })
				if err != nil || !strings.Contains(str(plain, "answer"), "READY") || strings.TrimSpace(streamed.String()) != str(plain, "answer") {
					t.Errorf("incomplete plain streamed response: %v", err)
				}

				id := M{"type": "string", "pattern": "^[a-z][a-z-]{0,19}$", "maxLength": 20}
				arguments := toolObject(M{"id": id, "labels": M{"type": "array", "items": M{"type": "string"}, "uniqueItems": true}}, "id", "labels")
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_agent_fix", Schema: "ChatAgentArguments",
					Prompt: "Return arguments with id test-slide and labels [one]. Follow the response JSON schema.",
					Input:  M{"id": "test-slide", "labels": []string{"one"}}, schemaInput: M{"arguments_schema": arguments}})
				if err != nil || !workflowValidateSchema(arguments, obj(result, "arguments")) {
					t.Errorf("structured generation did not satisfy the original contract: %v", err)
				}

				const lookup = "core.memory.search"
				function := chatToolWireName(lookup)
				search := toolObject(M{"query": M{"type": "string"}}, "query")
				tool, err := q.analysisValue(AnalysisRequest{Purpose: "chat_tools", nativeChatTools: true,
					Prompt: "Call function " + function + " with query test-slide. The next message must be a tool call.",
					Input: M{"user_request": "Call " + function + " with query test-slide.",
						"tools": []M{{"id": lookup, "name": "Find sample", "description": "Look up a sample by its name.", "input_schema": search}}}})
				calls := workflowRecords(tool["calls"])
				if err != nil || len(calls) != 1 || str(calls[0], "tool_id") != lookup ||
					!workflowValidateSchema(search, obj(calls[0], "arguments")) {
					t.Errorf("native call was not decoded against the selected tool: calls=%d text=%t error=%v", len(calls), str(tool, "answer") != "", err)
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
