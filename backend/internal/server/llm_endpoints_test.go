package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionedCompatibleAPIEndpoints(t *testing.T) {
	for _, prefix := range []string{"/api/paas/v4", "/api/coding/paas/v4"} {
		t.Run(prefix, func(t *testing.T) {
			s := testServer(t)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case prefix + "/models":
					writeJSON(w, 200, M{"data": []M{{"id": "synthetic-model"}}})
				case prefix + "/chat/completions":
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"OK\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
				default:
					t.Errorf("API base path was changed: %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer upstream.Close()
			base := upstream.URL + prefix + "/"
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": base, "model": "synthetic-model"}}}, 200)
			call(t, s, "POST", "/api/v1/admin/llm/models", M{"provider": "openai_compatible", "base_url": base}, 200)
			call(t, s, "POST", "/api/v1/admin/llm/connections/default/test", M{}, 200)
			_, err := s.job(context.Background(), func(q *request) bool {
				if q.llmStatus()["status"] != "OK" {
					t.Error("versioned endpoint health check failed")
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
