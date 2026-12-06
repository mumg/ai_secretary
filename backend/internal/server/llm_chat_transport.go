package server

import (
	"encoding/json"
	"strings"
)

// llmChatRequest maps application settings to the selected server's chat API.
// The managed runner consumes its allocation fields before forwarding to llama.cpp.
func llmChatRequest(cfg M, messages []M, schema json.RawMessage, strict bool, localParallel any) (endpoint string, payload M, reasoningSent bool) {
	provider := str(cfg, "provider")
	base := str(cfg, "base_url")
	thinking := boolean(cfg, "thinking_effective")
	reasoningLevel := int(num(cfg, "reasoning_fields"))
	payload = M{"model": cfg["model"], "messages": messages, "stream": true}
	if provider == "ollama" {
		options := M{"temperature": cfg["temperature"], "num_predict": -1, "num_gpu": -1}
		copyLLMOptions(options, cfg, "top_p", "top_k", "repeat_penalty", "seed")
		payload["options"] = options
		payload["truncate"], payload["shift"], payload["keep_alive"] = false, false, -1
		if reasoningLevel < 2 {
			payload["think"] = thinking
		}
		if len(schema) != 0 {
			payload["format"] = schema
		}
		return ollamaBaseURL(base) + "/api/chat", payload, reasoningLevel < 2
	}

	payload["temperature"] = cfg["temperature"]
	payload["stream_options"] = M{"include_usage": true}
	copyLLMOptions(payload, cfg, "top_p", "seed")
	switch provider {
	case "vllm":
		copyLLMOptions(payload, cfg, "top_k")
		if penalty, ok := cfg["repeat_penalty"]; ok {
			payload["repetition_penalty"] = penalty
		}
	case "llama_cpp", "llama_cpp_external", "fastflowlm":
		copyLLMOptions(payload, cfg, "top_k", "repeat_penalty")
	}
	if builtinLLMProvider(provider) {
		payload["local_context_length"], payload["local_parallel"] = cfg["context_length"], localParallel
	}
	templateRecovery := boolean(cfg, "repetition_template_control")
	if templateRecovery || (provider != "openai" && reasoningLevel < 2) {
		payload["chat_template_kwargs"] = M{"enable_thinking": thinking}
		reasoningSent = true
		// Generic compatible connections may be backed by Ollama or
		// another API that uses reasoning_effort. Named adapters use their
		// own template controls without guessing the model family.
		generic := provider == "openai_compatible" || provider == "lmstudio"
		if templateRecovery || (generic && reasoningLevel == 0) {
			payload["reasoning_effort"] = "none"
			if thinking {
				payload["reasoning_effort"] = "medium"
			}
		}
		if !thinking && boolean(cfg, "explicit_template_off") {
			obj(payload, "chat_template_kwargs")["reasoning_effort"] = "off"
			delete(payload, "reasoning_effort")
		}
	}
	if len(schema) != 0 {
		jsonSchema := M{"name": "response", "schema": schema}
		if strict {
			jsonSchema["strict"] = true
		}
		payload["response_format"] = M{"type": "json_schema", "json_schema": jsonSchema}
	}
	return openAIBaseURL(base) + "/chat/completions", payload, reasoningSent
}

// Inspect the provider's error message, not choices or echoed request fields.
func llmTemplateOffConflict(status int, payload M, body []byte) bool {
	if (status != 400 && status != 422 && status != 500) || obj(payload, "chat_template_kwargs")["enable_thinking"] != false {
		return false
	}
	var response struct {
		Error struct{ Message string }
	}
	return json.Unmarshal(body, &response) == nil &&
		strings.Contains(strings.ToLower(response.Error.Message), "conflicting thinking settings: enable_thinking=false with reasoning_effort=")
}

func copyLLMOptions(target, cfg M, keys ...string) {
	for _, key := range keys {
		if value, ok := cfg[key]; ok {
			target[key] = value
		}
	}
}

func ollamaBaseURL(base string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(base), "/"), "/api")
}
