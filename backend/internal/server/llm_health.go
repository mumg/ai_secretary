package server

import "sync"

// The model-list probe and inference requests both contribute to LLM health.
// A successful inference clears all errors, including earlier probe failures.
type llmHealthState struct {
	sync.Mutex
	key             string
	requestFailures int
	probeFailures   int
	lastGood        bool
}

func llmHealthKey(cfg M) string {
	return str(cfg, "provider") + "\x00" + str(cfg, "base_url") + "\x00" + str(cfg, "model")
}

func (h *llmHealthState) observeRequest(cfg M, outcome string) {
	if outcome == "cancelled" {
		return
	}
	h.Lock()
	defer h.Unlock()
	key := llmHealthKey(cfg)
	if h.key != key {
		// A late response from a previously selected model must not replace
		// the state of the current model.
		if h.key != "" {
			return
		}
		h.key = key
	}
	if outcome == "success" {
		h.requestFailures = 0
		h.probeFailures = 0
		h.lastGood = true
	} else {
		h.requestFailures++
	}
}

func (h *llmHealthState) observeProbe(cfg M, status, message string) (string, string, int) {
	h.Lock()
	defer h.Unlock()
	key := llmHealthKey(cfg)
	if h.key != key {
		h.key = key
		h.requestFailures = 0
		h.probeFailures = 0
		h.lastGood = false
	}
	if status == "OK" {
		h.probeFailures = 0
		h.lastGood = true
	} else {
		h.probeFailures++
	}
	if h.requestFailures >= 3 {
		return "ERROR", "Не удалось выполнить три запроса к модели подряд", h.requestFailures
	}
	if status != "OK" && h.probeFailures < 3 {
		if h.lastGood {
			return "OK", "API модели доступен", h.probeFailures
		}
		return "UNKNOWN", "Проверка API модели выполняется", h.probeFailures
	}
	return status, message, max(h.probeFailures, h.requestFailures)
}
