package server

import (
	"context"
	"testing"
)

func TestReviewOptionalSourceURL(t *testing.T) {
	s := testServer(t)
	const sourceURL = "https://source.example.test/messages/42?view=original#content"
	for _, invalid := range []any{"javascript:alert(1)", "//source.example.test", "https://user:password@source.example.test", 42} {
		call(t, s, "POST", "/api/v1/review", M{"category": "other", "title": "Synthetic review", "source_url": invalid}, 422)
	}
	legacy := call(t, s, "POST", "/api/v1/review", M{"category": "other", "title": "Synthetic review", "source_url": sourceURL, "payload": M{"description": "Synthetic content"}}, 201).(map[string]any)
	item := call(t, s, "GET", "/api/v1/review/"+str(legacy, "id"), nil, 200).(map[string]any)
	if obj(item, "source")["url"] != sourceURL {
		t.Fatal("explicit integration source was not preserved")
	}
	call(t, s, "PUT", "/api/v1/review/"+str(legacy, "id")+"/field", M{"revision": item["revision"], "path": []string{"source_url"}, "value": "https://other.example.test"}, 422)
	plain := call(t, s, "POST", "/api/v1/review", M{"category": "other", "title": "Synthetic manual review"}, 201).(map[string]any)
	if v := call(t, s, "GET", "/api/v1/review/"+str(plain, "id"), nil, 200).(map[string]any); v["source"] != nil {
		t.Fatal("review without source must not invent a link")
	}

	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic source-link input"}, 201).(map[string]any)
	g := workflowLinear([]string{"core.trigger", "core.set", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"values": M{"context.original_url": sourceURL, "context.description": "Synthetic proposal"}}
	g.Nodes[2].Parameters = M{"source_url": "=context.original_url"}
	id := workflowTestDefinition(t, s, g)
	run := call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any)
	s.drainWorkflow(context.Background(), str(run, "id"))
	var review M
	ragJob(t, s, func(q *request) { review = q.wfOne(`SELECT * FROM wf_reviews WHERE run_id=$1`, run["id"]) })
	item = call(t, s, "GET", "/api/v1/review/"+str(review, "id"), nil, 200).(map[string]any)
	if item["source_url"] != sourceURL || obj(item, "source")["url"] != sourceURL {
		t.Fatal("workflow source expression was not resolved and saved")
	}
	edited := call(t, s, "PUT", "/api/v1/review/"+str(review, "id")+"/field", M{"revision": item["revision"], "path": []string{"description"}, "value": "Updated synthetic proposal"}, 200).(map[string]any)
	if obj(edited, "source")["url"] != sourceURL {
		t.Fatal("editing semantic content changed the source link")
	}
}
