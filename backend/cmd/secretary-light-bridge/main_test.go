package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestBundledPagesAndAPIExcludeAdministration(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.html"), []byte(`<html><head></head><body><a class="icon-button" href="/admin">Settings</a><script src="/app/assets/setup-wizard-redirect.js?v=1" defer></script></body></html>`), 0600); err != nil {
		t.Fatal(err)
	}
	called := false
	token := strings.Repeat("a", 64)
	handler := newHandler(dir, "http://127.0.0.1:39100", token, roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		if r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" || r.URL.Path != "/api/v1/tasks" {
			t.Fatalf("unexpected forwarded request: %#v", r)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tasks":[]}`)), Header: make(http.Header)}, nil
	}))
	request := func(path, origin string, authorized bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://127.0.0.1:39100"+path, nil)
		if authorized {
			r.AddCookie(&http.Cookie{Name: "secretary_light_session", Value: token})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request("/app/", "", false); w.Code != 403 {
		t.Fatal("unauthorized local process reached interface", w.Code)
	}
	if w := request("/app/?connect="+token, "", false); w.Code != 303 || w.Result().Cookies()[0].Value != token {
		t.Fatal("session bootstrap failed", w.Code)
	}
	if w := request("/admin", "", true); w.Code != 403 {
		t.Fatal("admin page exposed", w.Code)
	}
	if w := request("/api/v1/admin/settings", "", true); w.Code != 403 {
		t.Fatal("admin API exposed", w.Code)
	}
	if w := request("/api/v1/tasks", "https://foreign.example.test", true); w.Code != 403 {
		t.Fatal("cross-origin request accepted", w.Code)
	}
	if w := request("/app/", "", true); w.Code != 200 || strings.Contains(w.Body.String(), "setup-wizard-redirect.js") || !strings.Contains(w.Body.String(), "light-client.css") {
		t.Fatal("bundled interface failed", w.Code, w.Body.String())
	}
	if w := request("/app/assets/light-client.css", "", true); w.Code != 200 || !strings.Contains(w.Body.String(), `a[href="/admin"]`) {
		t.Fatal("settings link not hidden", w.Code)
	}
	if w := request("/api/v1/tasks", "http://127.0.0.1:39100", true); w.Code != 200 || !called {
		t.Fatal("user API not forwarded", w.Code)
	}
}

func TestOpaqueEditorAssetsKeepSandboxAcrossRemoteBridge(t *testing.T) {
	origin := "http://127.0.0.1:39100"
	handler := newHandler(t.TempDir(), origin, "token", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Request: r, Body: io.NopCloser(strings.NewReader("editor")), Header: http.Header{"Content-Security-Policy": []string{"sandbox allow-scripts; default-src 'none'; script-src secretary.internal/api/v1/editor-assets/package/digest/editor/ 'unsafe-inline'; connect-src secretary.internal/api/v1/editor-assets/package/digest/editor/"}}}, nil
	}))
	for _, item := range []struct {
		method, path, from string
		status             int
	}{{"GET", "/api/v1/editor-assets/package/digest/editor/engine.js", "null", 200}, {"GET", "/api/v1/tasks", "null", 403}, {"POST", "/api/v1/editor-assets/package/digest/editor/engine.js", "null", 403}, {"GET", "/api/v1/editor-assets/package/digest/editor/engine.js", "https://foreign.example.test", 403}} {
		r := httptest.NewRequest(item.method, origin+item.path, nil)
		r.Header.Set("Origin", item.from)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != item.status {
			t.Fatal(item, w.Code)
		}
		if w.Code == 200 {
			policy := w.Header().Get("Content-Security-Policy")
			if strings.Contains(policy, "secretary.internal") || !strings.Contains(policy, "127.0.0.1:39100/api/v1/editor-assets/") || !strings.Contains(policy, "sandbox allow-scripts") {
				t.Fatal(policy)
			}
		}
	}
}
