package server

import "testing"

func TestLLMHealthShowsOnlyRepeatedFailuresAndRecovers(t *testing.T) {
	var health llmHealthState
	cfg := M{"provider": "openai", "base_url": "https://model.example.test/v1", "model": "sample"}
	for attempt := 1; attempt <= 2; attempt++ {
		health.observeRequest(cfg, "timeout")
		status, _, failures := health.observeProbe(cfg, "OK", "API модели доступен")
		if status != "OK" || failures != attempt {
			t.Fatalf("attempt %d: %s, failures %d", attempt, status, failures)
		}
	}
	health.observeRequest(cfg, "timeout")
	if status, _, failures := health.observeProbe(cfg, "OK", "API модели доступен"); status != "ERROR" || failures != 3 {
		t.Fatalf("third failure: %s, failures %d", status, failures)
	}
	health.observeRequest(cfg, "success")
	if status, _, failures := health.observeProbe(cfg, "OK", "API модели доступен"); status != "OK" || failures != 0 {
		t.Fatalf("success did not clear failures: %s, failures %d", status, failures)
	}
	health.observeRequest(cfg, "cancelled")
	if _, _, failures := health.observeProbe(cfg, "OK", "API модели доступен"); failures != 0 {
		t.Fatal("cancelled request counted as failure")
	}
	for attempt := 1; attempt <= 3; attempt++ {
		status, _, _ := health.observeProbe(cfg, "ERROR", "LLM недоступен")
		if attempt < 3 && status != "OK" || attempt == 3 && status != "ERROR" {
			t.Fatalf("probe %d: %s", attempt, status)
		}
	}
	health.observeRequest(cfg, "success")
	if status, _, failures := health.observeProbe(cfg, "OK", "API модели доступен"); status != "OK" || failures != 0 {
		t.Fatalf("success did not clear probe failures: %s, failures %d", status, failures)
	}
}

func TestLLMHealthConnectionsAreIndependent(t *testing.T) {
	var health llmHealthState
	first := M{"connection_id": "first", "provider": "ollama", "base_url": "http://model.example.test", "model": "sample", "api_key": "synthetic-one"}
	second := copyMap(first)
	second["connection_id"] = "second"
	second["api_key"] = "synthetic-two"
	for i := 0; i < 3; i++ {
		health.observeRequest(first, "timeout")
	}
	if status, _, _ := health.observeProbe(first, "OK", ""); status != "ERROR" {
		t.Fatal("missing first connection failure")
	}
	if status, _, failures := health.observeProbe(second, "OK", ""); status != "OK" || failures != 0 {
		t.Fatal("first connection affected second")
	}
	health.observeRequest(second, "success")
	if status, _, _ := health.observeProbe(first, "OK", ""); status != "ERROR" {
		t.Fatal("success on second cleared first errors")
	}
	changed := copyMap(first)
	changed["api_key"] = "synthetic-replaced"
	if status, _, failures := health.observeProbe(changed, "OK", ""); status != "OK" || failures != 0 {
		t.Fatal("changed credentials retained obsolete failures")
	}
	health.observeRequest(first, "timeout")
	if _, _, failures := health.observeProbe(changed, "OK", ""); failures != 0 {
		t.Fatal("late obsolete request replaced active state")
	}
}
