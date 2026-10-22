package support

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestRecoveryAPIsUseOnlyFixedOperationsAndProjectResults(t *testing.T) {
	for _, tool := range []string{"mts_link_auth_reset", "analysis_wake"} {
		t.Run(tool, func(t *testing.T) {
			status := 200
			private := "SYNTHETIC_PRIVATE_PROVIDER_ERROR"
			var malformed bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path, payload := "/api/v1/admin/mts-link/authorization:reset", `{"confirm":true}`
				if tool == "analysis_wake" {
					path, payload = "/api/v1/system/processing/force", `{}`
				}
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				b, _ := json.Marshal(body)
				if r.Method != "POST" || r.URL.Path != path || string(b) != payload || r.URL.RawQuery != "" {
					t.Error("unexpected repair request")
				}
				w.WriteHeader(status)
				result := map[string]any{"reset": true, "sources": 1, "enabled": false, "reauthorization_required": true, "private": private}
				if tool == "analysis_wake" {
					result = map[string]any{"released": 4, "queues": map[string]int{"events": 1, "task_extraction": 1, "thread_topics": 2, "chat": 0}, "private": private}
				}
				if malformed {
					result = map[string]any{"private": private}
				}
				json.NewEncoder(w).Encode(result)
			}))
			defer server.Close()
			h := NewLocalHost(fixtureDir(t), fixtureDir(t))
			_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
			h.Options.APIPort, _ = strconv.Atoi(port)
			invoke := h.mtsLinkAuthReset
			if tool == "analysis_wake" {
				invoke = h.analysisWake
			}
			for _, tc := range []struct {
				code int
				want string
			}{{200, "ok"}, {404, "unsupported"}, {405, "unsupported"}, {409, "denied"}, {500, "failed"}} {
				status = tc.code
				r := invoke(context.Background())
				definition, _ := definition(tool)
				b, _ := json.Marshal(r)
				if r.Status != tc.want || !validResult(definition, r) || strings.Contains(string(b), private) {
					t.Fatal("invalid repair result", r)
				}
			}
			status, malformed = 200, true
			if r := invoke(context.Background()); r.Status != "failed" {
				t.Fatal("unverified result reported success")
			}
		})
	}
}

func TestRecoveryCommandsNeedConsentAndCannotChooseAnAccountOrPath(t *testing.T) {
	for _, name := range []string{"mts_link_auth_reset", "analysis_wake"} {
		h := &fakeHost{}
		e := &Engine{Host: h, Audit: &memoryAudit{}}
		if r, err := e.Execute(context.Background(), command(1, name, Arguments{Apply: true})); err != nil || r.Result.Status != "denied" || h.repairs != 0 {
			t.Fatal("repair executed without local consent")
		}
		e.ConfirmRepair = func(context.Context, Command) bool { return true }
		if r, err := e.Execute(context.Background(), command(2, name, Arguments{Apply: true, Target: 1})); err != nil || r.Result.Status != "invalid_request" || h.repairs != 0 {
			t.Fatal("arbitrary target accepted")
		}
		if _, ok := repairDescription(Command{Tool: name, Arguments: Arguments{Apply: true}}); !ok {
			t.Fatal("local confirmation missing")
		}
	}
}
