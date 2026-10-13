package exchangeclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestDoDetailedSpoolsResponseBeyondMemoryLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := strings.Repeat("x", 1<<20)
		for range 65 {
			_, _ = io.WriteString(w, chunk)
		}
	}))
	defer server.Close()
	status, body, diagnostic, err := DoDetailedSpool(context.Background(), Config{URL: server.URL, AuthType: "noauth"}, "<m:GetItem/>")
	if err != nil {
		t.Fatal(err)
	}
	path := body.path
	if status != http.StatusOK || !diagnostic.DiskCached || diagnostic.ResponseBytes != 65<<20 || path == "" {
		t.Fatalf("response was not cached on disk: status=%d bytes=%d disk=%t", status, diagnostic.ResponseBytes, diagnostic.DiskCached)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("cache file is not private: %v %v", info, err)
	}
	if count, err := io.Copy(io.Discard, body); err != nil || count != 65<<20 {
		t.Fatalf("cached response incomplete: %d %v", count, err)
	}
	if err := body.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cache file was not removed: %v", err)
	}
}
