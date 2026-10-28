package server

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLLMGenerationTimingExcludesWaitingAndTrailingUsage(t *testing.T) {
	var count llmTokenCount
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	count.begin([]M{{"content": "Synthetic input"}}, nil)
	if ms, _ := count.generationTiming(); ms != nil {
		t.Fatal("prompt/slot wait became generation time")
	}
	count.generationChunk(start.Add(time.Minute))
	if ms, _ := count.generationTiming(); ms != nil {
		t.Fatal("one burst fabricated a decoding interval")
	}
	count.generationChunk(start.Add(time.Minute + 2*time.Second))
	count.observe(M{"usage": M{"completion_tokens": float64(80)}})
	ms, estimated := count.generationTiming()
	if ms == nil || *ms != 2000 || !estimated {
		t.Fatal("wait was included or stream timing lost", ms, estimated)
	}
	// Usage frames and finalization do not advance the last content timestamp.
	count.observe(M{"usage": M{"completion_tokens": float64(80)}})
	count.finish()
	ms, _ = count.generationTiming()
	if ms == nil || *ms != 2000 {
		t.Fatal("trailing usage/idle time changed generation duration")
	}
	count.observe(M{"eval_duration": float64(1500000000)})
	ms, estimated = count.generationTiming()
	if ms == nil || *ms != 1500 || estimated {
		t.Fatal("Ollama decoding duration did not replace the estimate")
	}
	var jsonReply llmTokenCount
	jsonReply.observe(M{"usage": M{"completion_tokens": float64(80)}})
	if ms, _ := jsonReply.generationTiming(); ms != nil {
		t.Fatal("non-streaming latency fabricated a generation duration")
	}
	jsonReply.observe(M{"timings": M{"predicted_ms": float64(250)}})
	ms, estimated = jsonReply.generationTiming()
	if ms == nil || *ms != 250 || estimated {
		t.Fatal("llama.cpp timing was lost")
	}
}

func TestLLMGenerationSpeedIsLiveWeightedAndProviderScoped(t *testing.T) {
	s := testServer(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, M{"models": []M{{"name": "synthetic-speed"}}, "data": []M{{"id": "synthetic-speed"}}})
	}))
	defer up.Close()
	a := routingConnection(t, s, "Synthetic provider A", "ollama", up.URL, "synthetic-speed", "", M{})
	b := routingConnection(t, s, "Synthetic provider B", "openai_compatible", up.URL, "synthetic-speed", "", M{})
	for _, row := range []struct {
		connection, provider, model, outcome string
		tokens                               int
		generation                           any
		old, estimated                       bool
	}{
		{str(a, "id"), "ollama", "synthetic-speed", "success", 80, 2000, false, false},
		{str(a, "id"), "ollama", "synthetic-speed", "success", 20, 500, false, false},
		{str(a, "id"), "ollama", "synthetic-speed", "success", 10000, nil, false, false},
		{str(a, "id"), "ollama", "synthetic-speed", "success", 10000, 1, true, false},
		{str(a, "id"), "ollama", "other-model", "success", 10000, 1, false, false},
		{str(b, "id"), "openai_compatible", "synthetic-speed", "success", 10, 1000, false, false},
		{str(a, "id"), "ollama", "synthetic-speed", "pending", 80, 1000, false, true},
	} {
		_, err := s.Pool.Exec(t.Context(), `INSERT INTO llm_recent_requests(connection_id,provider,model,request_type,outcome,phase,finished_at,lease_until,output_tokens,generation_ms,generation_ms_estimated,duration_ms,wait_ms)
 VALUES($1,$2,$3,'synthetic-speed',$4,'running',CASE WHEN $4='pending' THEN NULL WHEN $7 THEN now()-interval '2 days' ELSE now() END,now()+interval '1 hour',$5,$6,$8,100000,50000)`, row.connection, row.provider, row.model, row.outcome, row.tokens, row.generation, row.old, row.estimated)
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.job(context.Background(), func(q *request) bool {
		for i := 0; i < 2; i++ {
			components := q.modelStatuses()
			found := map[string]M{}
			for _, component := range components {
				if component["component_type"] == "llm" {
					found[str(component, "connection_id")] = obj(component, "metrics")
				}
			}
			if math.Abs(num(found[str(a, "id")], "avg_tokens_per_second")-180.0/3.5) > 0.0001 || num(found[str(a, "id")], "avg_tokens_per_second_estimated") != 1 || num(found[str(b, "id")], "avg_tokens_per_second") != 10 {
				t.Fatal("provider speeds mixed, averaged without weights, included waits, or lost live usage", found)
			}
		}
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
}
