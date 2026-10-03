package server

import (
	"context"
	"errors"
	"github.com/mumg/ai_secretary/backend/internal/config"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGatewayLocalSetupPersistsAndDoesNotExposeAdmin(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, config.Config{DataDir: dir, LocalOnly: true}, "test")
	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/api/v1/admin/gateway", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "not_configured") {
		t.Fatal(w.Body.String())
	}
	if s.gateway.settings.Address != defaultGatewayAddress {
		t.Fatal("missing default address")
	}
	id := s.gateway.settings.ID
	if len(id) != 36 {
		t.Fatal(id)
	}
	s2 := New(nil, config.Config{DataDir: dir, LocalOnly: true}, "test")
	if e := s2.gatewayLoad(); e != nil || s2.gateway.settings.ID != id {
		t.Fatal("UID not persisted", e)
	}
	for _, path := range []string{"/admin/", "/api/v1/admin/settings", "/api/v1/admin/gateway/qr", "/api/v1/admin/gateway/desktop", "/api/v1/admin/mobile-identity"} {
		w := httptest.NewRecorder()
		s.gatewayHandler().ServeHTTP(w, httptest.NewRequest("POST", "https://gateway.test"+path, strings.NewReader("{}")))
		if w.Code != 403 {
			t.Fatal("tunnel exposed", path, w.Code)
		}
	}
	w := request("POST", "/api/v1/admin/gateway/qr", "")
	if w.Code != 409 {
		t.Fatal(w.Code)
	}
	w = request("POST", "/api/v1/admin/gateway/desktop", "")
	if w.Code != 409 {
		t.Fatal("desktop file issued without gateway registration", w.Code)
	}
	if s.gatewayDir() != filepath.Join(dir, "gateway") {
		t.Fatal(s.gatewayDir())
	}
}

func TestGatewayProxySettingsRemainPrivateAndCanBeChanged(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, config.Config{DataDir: dir, LocalOnly: true}, "test")
	request := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(method, "http://localhost/api/v1/admin/gateway/proxy", strings.NewReader(body)))
		return w
	}
	w := request("PUT", `{"proxy_url":"http://proxy.example:8080","proxy_username":"employee","proxy_password":"secret"}`)
	if w.Code != 200 || strings.Contains(w.Body.String(), `"proxy_password":"secret"`) || !strings.Contains(w.Body.String(), `"proxy_password_set":true`) {
		t.Fatalf("proxy save leaked credentials or failed: %d %s", w.Code, w.Body.String())
	}
	if w := request("PUT", `{"proxy_url":"http://employee:secret@proxy.example:8080","proxy_username":"","proxy_password":""}`); w.Code != 422 {
		t.Fatalf("accepted credentials in URL: %d", w.Code)
	}
	w = request("PUT", `{"proxy_url":"http://proxy.example:8080","proxy_username":"employee","proxy_password":""}`)
	if w.Code != 200 || s.gateway.settings.Proxy.Password != "secret" {
		t.Fatal("empty password did not preserve existing credential")
	}
	s2 := New(nil, config.Config{DataDir: dir, LocalOnly: true}, "test")
	if err := s2.gatewayLoad(); err != nil || s2.gateway.settings.Proxy.Password != "secret" {
		t.Fatal("proxy credential not persisted", err)
	}
	w = request("PUT", `{"proxy_url":"http://proxy.example:8080","proxy_auth_mode":"ntlm","proxy_username":"DOMAIN\\employee","proxy_password":"secret"}`)
	if w.Code != 200 || s.gateway.settings.Proxy.AuthMode != "ntlm" || strings.Contains(w.Body.String(), `"proxy_password":"secret"`) {
		t.Fatal("NTLM proxy setting was not saved privately", w.Code, w.Body.String())
	}
	w = request("PUT", `{"proxy_url":"","proxy_username":"","clear_password":true}`)
	if w.Code != 200 || s.gateway.settings.Proxy.URL != "" || s.gateway.settings.Proxy.Password != "" {
		t.Fatal("proxy was not cleared")
	}
}

func TestGatewayComponentOnlyForRegisteredConnection(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	status := func() string {
		result := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		for _, item := range result["components"].([]any) {
			component := item.(map[string]any)
			if component["id"] == "gateway" {
				return component["status"].(string)
			}
		}
		return "missing"
	}
	if got := status(); got != "missing" {
		t.Fatalf("unregistered gateway shown: %s", got)
	}
	if err := s.gatewayLoad(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(s.gatewayDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.gatewayDir(), "mobile-qr.png"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := status(); got != "DISABLED" {
		t.Fatalf("paused gateway: %s", got)
	}
	s.gateway.settings.Enabled = true
	if got := status(); got != "DEGRADED" {
		t.Fatalf("disconnected gateway: %s", got)
	}
	s.gateway.connected = true
	if got := status(); got != "OK" {
		t.Fatalf("connected gateway: %s", got)
	}
}

func TestGatewayReregistrationKeepsOldIdentityUntilSuccess(t *testing.T) {
	s := New(nil, config.Config{DataDir: t.TempDir(), LocalOnly: true}, "test")
	if err := s.gatewayLoad(); err != nil {
		t.Fatal(err)
	}
	originalID := s.gateway.settings.ID
	fakeEnroll := func(ctx context.Context, dir, address, id, root string) error {
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "mobile-qr.png"), []byte(id), 0600)
	}
	if err := s.registerGateway(context.Background(), defaultGatewayAddress, false, fakeEnroll); err != nil {
		t.Fatal(err)
	}
	if s.gateway.settings.ID != originalID || !s.gatewayReady() {
		t.Fatal("initial UID was not used")
	}
	oldSettings, oldDir := s.gateway.settings, s.gatewayDir()
	s.gateway.connected = true
	now := time.Now()
	s.gateway.lastConnected = &now
	failEnroll := func(ctx context.Context, dir, address, id, root string) error {
		if id == originalID {
			t.Fatal("UID reused")
		}
		s.gateway.mu.Lock()
		defer s.gateway.mu.Unlock()
		if s.gateway.settings != oldSettings || !s.gateway.connected || !s.gatewayReady() {
			t.Fatal("old identity interrupted during issuance")
		}
		return errors.New("unavailable")
	}
	if err := s.registerGateway(context.Background(), "https://replacement.test", true, failEnroll); err == nil {
		t.Fatal("expected failure")
	}
	if s.gateway.settings != oldSettings || !s.gateway.connected || !s.gatewayReady() {
		t.Fatal("old identity lost on failure")
	}
	// Model the connector callback taking the state lock during cancellation.
	ctx, cancel := context.WithCancel(context.Background())
	s.gateway.cancel = cancel
	s.gateway.done = make(chan struct{})
	go func() {
		<-ctx.Done()
		s.gateway.mu.Lock()
		s.gateway.connected = false
		s.gateway.mu.Unlock()
		close(s.gateway.done)
	}()
	if err := s.registerGateway(context.Background(), "https://replacement.test", true, fakeEnroll); err != nil {
		t.Fatal(err)
	}
	if s.gateway.settings.ID == originalID || !s.gateway.settings.Enabled || s.gateway.lastConnected != nil || s.gateway.connected {
		t.Fatal("replacement not activated")
	}
	if _, err := os.Stat(oldDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("obsolete keys retained", err)
	}
	s2 := New(nil, s.Config, "test")
	if err := s2.gatewayLoad(); err != nil || s2.gateway.settings != s.gateway.settings || !s2.gatewayReady() {
		t.Fatal("replacement not persisted", err)
	}
	if s2.gatewayDir() != s.gatewayDir() {
		t.Fatal("replacement QR directory not selected")
	}

}

func TestGatewayRetryNeverReusesAttemptedUID(t *testing.T) {
	for _, scenario := range []string{"network failure", "interrupted request", "legacy incomplete", "save failure"} {
		t.Run(scenario, func(t *testing.T) {
			s := New(nil, config.Config{DataDir: t.TempDir(), LocalOnly: true}, "test")
			if err := s.gatewayLoad(); err != nil {
				t.Fatal(err)
			}
			id := s.gateway.settings.ID
			attemptedDir := filepath.Join(s.Config.DataDir, "gateway-"+id)
			if scenario == "interrupted request" {
				if err := os.Mkdir(attemptedDir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "legacy incomplete" {
				if err := os.Mkdir(s.gatewayDir(), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if scenario == "save failure" {
				if err := os.Mkdir(filepath.Join(s.Config.DataDir, "gateway.json.tmp"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			attemptedID := ""
			failEnroll := func(ctx context.Context, dir, address, uid, root string) error {
				attemptedID = uid
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				return errors.New("request may have reached gateway")
			}
			if err := s.registerGateway(context.Background(), defaultGatewayAddress, false, failEnroll); err == nil {
				t.Fatal("expected error")
			}
			if scenario == "save failure" {
				if err := os.Remove(filepath.Join(s.Config.DataDir, "gateway.json.tmp")); err != nil {
					t.Fatal(err)
				}
			}
			if (scenario == "interrupted request" || scenario == "legacy incomplete") && attemptedID == id {
				t.Fatal("consumed UID reused")
			}
			previousAttempt := attemptedID
			_ = s.registerGateway(context.Background(), defaultGatewayAddress, false, failEnroll)
			if attemptedID == previousAttempt {
				t.Fatal("retry reused attempted UID")
			}
		})
	}
}

func TestGatewayRegistrationNeedsOnlyAddress(t *testing.T) {
	s := New(nil, config.Config{DataDir: t.TempDir(), LocalOnly: true}, "test")
	for _, route := range []string{"enroll", "reregister"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://localhost/api/v1/admin/gateway/"+route, strings.NewReader(`{"gateway":"https://127.0.0.1:0"}`)))
		if w.Code != 409 || !strings.Contains(w.Body.String(), "сертификаты") {
			t.Fatal("name or invitation required", w.Code, w.Body.String())
		}
	}
}
