package support

import "context"

func (h *LocalHost) mtsLinkAuthReset(ctx context.Context) Result {
	// No fallback to SQL writes, credential-file editing or URL changes. Older
	// applications must be updated before this operation can be performed.
	v, status, err := h.http(ctx, "POST", h.api()+"/api/v1/admin/mts-link/authorization:reset", []byte(`{"confirm":true}`), "application/json")
	if status == 404 || status == 405 {
		return Result{Status: "unsupported"}
	}
	if status == 409 {
		return Result{Status: "denied"}
	}
	if err != nil || status != 200 || v["reset"] != true || number(v, "sources") != 1 || v["enabled"] != false || v["reauthorization_required"] != true {
		return Result{Status: "failed"}
	}
	return report(map[string]int64{"plan_ready": 1, "permission_granted": 1, "applied": 1, "verified": 1, "source_matches": 1})
}

func (h *LocalHost) analysisWake(ctx context.Context) Result {
	v, status, err := h.http(ctx, "POST", h.api()+"/api/v1/system/processing/force", []byte(`{}`), "application/json")
	if status == 409 {
		return Result{Status: "denied"}
	}
	if status == 404 || status == 405 {
		return Result{Status: "unsupported"}
	}
	queues, ok := v["queues"].(map[string]any)
	if err != nil || status != 200 || !ok {
		return Result{Status: "failed"}
	}
	m := map[string]int64{"plan_ready": 1, "permission_granted": 1, "applied": 1, "verified": 1}
	var total int64
	for _, key := range []string{"events", "task_extraction", "thread_topics", "chat"} {
		if value, ok := queues[key].(float64); !ok || value < 0 || value > 1<<40 || value != float64(int64(value)) {
			return Result{Status: "failed"}
		}
		m[key] = number(queues, key)
		total += m[key]
	}
	if released, ok := v["released"].(float64); !ok || released != float64(total) {
		return Result{Status: "failed"}
	}
	m["released"] = total
	return report(m)
}
