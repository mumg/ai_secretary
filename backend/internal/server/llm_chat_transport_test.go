package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLocalInferenceChatAPIContracts(t *testing.T) {
	for _, tc := range []struct {
		provider, base, chat, models, penalty string
		managed                               bool
	}{
		{"ollama", "https://inference.example.test/proxy/api/", "/proxy/api/chat", "/proxy/api/tags", "repeat_penalty", false},
		{"vllm", "https://inference.example.test/proxy/v1/", "/proxy/v1/chat/completions", "/proxy/v1/models", "repetition_penalty", false},
		{"llama_cpp_external", "https://inference.example.test/proxy", "/proxy/v1/chat/completions", "/proxy/v1/models", "repeat_penalty", false},
		{"llama_cpp", "http://127.0.0.1:19900", "/v1/chat/completions", "/v1/models", "repeat_penalty", true},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			t.Setenv("LOCAL_LLM_URL", "http://127.0.0.1:19900")
			cfg := M{"provider": tc.provider, "base_url": tc.base, "model": "example", "temperature": .2,
				"top_k": 20, "top_p": .9, "repeat_penalty": 1.15, "seed": 4, "context_length": 8192}
			schema := json.RawMessage(`{"type":"object"}`)
			endpoint, payload, reasoning := llmChatRequest(cfg, []M{{"role": "user", "content": "Example"}}, schema, false, 2)
			if !strings.HasSuffix(endpoint, tc.chat) || payload["stream"] != true || !reasoning {
				t.Fatalf("unexpected chat transport: %s %v", endpoint, payload)
			}
			if endpoint, err := modelListURL(tc.provider, tc.base); err != nil || !strings.HasSuffix(endpoint, tc.models) {
				t.Fatalf("unexpected discovery transport: %s %v", endpoint, err)
			}
			if tc.managed != (num(payload, "local_context_length") == 8192 && num(payload, "local_parallel") == 2) {
				t.Fatal("managed allocation fields crossed the API boundary")
			}
			options := payload
			if tc.provider == "ollama" {
				options = obj(payload, "options")
				if payload["think"] != false || payload["truncate"] != false || payload["shift"] != false ||
					payload["format"] == nil || payload["response_format"] != nil || num(options, "num_predict") != -1 {
					t.Fatalf("invalid Ollama request: %v", payload)
				}
			} else if obj(obj(payload, "response_format"), "json_schema")["schema"] == nil ||
				obj(payload, "chat_template_kwargs")["enable_thinking"] != false ||
				obj(payload, "stream_options")["include_usage"] != true || payload["reasoning_effort"] != nil ||
				payload["think"] != nil || payload["format"] != nil || payload["options"] != nil {
				t.Fatalf("invalid OpenAI-compatible request: %v", payload)
			}
			if num(options, tc.penalty) != 1.15 || num(options, "top_k") != 20 ||
				num(options, "top_p") != .9 || num(options, "seed") != 4 || options["max_tokens"] != nil {
				t.Fatalf("incorrect sampling parameters: %v", options)
			}
			cfg["reasoning_fields"] = 2
			_, payload, reasoning = llmChatRequest(cfg, nil, nil, false, 2)
			if reasoning || payload["think"] != nil || payload["chat_template_kwargs"] != nil ||
				payload["format"] != nil || payload["response_format"] != nil {
				t.Fatalf("plain request still contains disabled options: %v", payload)
			}
		})
	}
}

func TestVLLMStructuralGrammarKeepsRuntimeContract(t *testing.T) {
	source := json.RawMessage(`{"type":"object","required":["id","items"],"additionalProperties":false,"properties":{"id":{"type":"string","pattern":"^[a-z]+$","maxLength":8},"items":{"type":"array","uniqueItems":true,"minItems":1,"items":{"anyOf":[{"type":"integer","minimum":1},{"type":"string","const":"unknown"}]}},"literal":{"const":{"format":"literal","minLength":1}}}}`)
	expected := `{"type":"object","required":["id","items"],"additionalProperties":false,"properties":{"id":{"type":"string"},"items":{"type":"array","minItems":1,"items":{"anyOf":[{"type":"integer"},{"type":"string","const":"unknown"}]}},"literal":{"const":{"format":"literal","minLength":1}}}}`
	if actual := string(vllmGrammarSchema(source)); actual != expected {
		t.Fatalf("unexpected vLLM grammar: %s", actual)
	}
	var contract M
	check(json.Unmarshal(source, &contract))
	if workflowValidateSchema(contract, M{"id": "invalid_id", "items": []int{1, 1}}) ||
		!workflowValidateSchema(contract, M{"id": "valid", "items": []int{1}}) {
		t.Fatal("runtime contract did not retain semantic validation")
	}
}
