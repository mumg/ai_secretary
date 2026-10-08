package exchangeclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDoDetailedReportsAuthenticationChallengeWithoutPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("WWW-Authenticate", "NTLM sensitive-challenge")
		w.Header().Add("WWW-Authenticate", `Basic realm="example"`)
		w.Header().Set("Server", "Test-EWS")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	status, _, diagnostic, err := DoDetailed(context.Background(), Config{URL: server.URL, Username: "user@example.test", Password: "fake-password", AuthType: "basic"}, "<m:GetFolder/>")
	if err != nil || status != http.StatusUnauthorized || diagnostic.Server != "Test-EWS" {
		t.Fatalf("unexpected EWS response: status=%d diagnostic=%+v err=%v", status, diagnostic, err)
	}
	challenges := strings.Join(diagnostic.AuthChallenges, ",")
	if challenges != "NTLM,Basic" || strings.Contains(challenges, "sensitive-challenge") {
		t.Fatalf("unsafe authentication diagnostics: %q", challenges)
	}
}
