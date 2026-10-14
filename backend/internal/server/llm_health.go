package server

import (
	"crypto/sha256"
	"fmt"
	"sync"
)

// The model-list probe and inference requests both contribute to LLM health.
// A successful inference clears all errors, including earlier probe failures.
type llmHealthState struct {
	sync.Mutex
	states map[string]*llmConnectionHealth
}

type llmConnectionHealth struct {
	key             string
	requestFailures int
	probeFailures   int
	lastGood        bool
}

func llmHealthKey(cfg M) string {
	return str(cfg, "provider") + "\x00" + str(cfg, "base_url") + "\x00" + str(cfg, "model") + fmt.Sprintf("\x00%x", sha256.Sum256([]byte(str(cfg, "api_key"))))
}

func llmConnectionID(cfg M) string {
	id := str(cfg, "connection_id")
	if id == "" {
		return "default"
	}
	return id
}

// Caller holds the manager mutex. Connections with identical URLs/models still
// have independent credentials and failure histories.
func (h *llmHealthState) connection(cfg M) *llmConnectionHealth {
	if h.states == nil {
		h.states = map[string]*llmConnectionHealth{}
	}
	id := llmConnectionID(cfg)
	if h.states[id] == nil {
		h.states[id] = &llmConnectionHealth{}
	}
	return h.states[id]
}

func (h *llmHealthState) observeRequest(cfg M, outcome string) {
	if outcome == "cancelled" {
		return
	}
	h.Lock()
	defer h.Unlock()
	state := h.connection(cfg)
	key := llmHealthKey(cfg)
	if state.key != key {
		// A late response from a previously selected model must not replace
		// the state of the current model.
		if state.key != "" {
			return
		}
		state.key = key
	}
	if outcome == "success" {
		state.requestFailures = 0
		state.probeFailures = 0
		state.lastGood = true
	} else {
		state.requestFailures++
	}
}

func (h *llmHealthState) observeProbe(cfg M, status, message string) (string, string, int) {
	h.Lock()
	defer h.Unlock()
	state := h.connection(cfg)
	key := llmHealthKey(cfg)
	if state.key != key {
		state.key = key
		state.requestFailures = 0
		state.probeFailures = 0
		state.lastGood = false
	}
	if status == "OK" {
		state.probeFailures = 0
		state.lastGood = true
	} else {
		state.probeFailures++
	}
	if state.requestFailures >= 3 {
		return "ERROR", "Не удалось выполнить три запроса к модели подряд", state.requestFailures
	}
	if status != "OK" && state.probeFailures < 3 {
		if state.lastGood {
			return "OK", "API модели доступен", state.probeFailures
		}
		return "UNKNOWN", "Проверка API модели выполняется", state.probeFailures
	}
	return status, message, max(state.probeFailures, state.requestFailures)
}
