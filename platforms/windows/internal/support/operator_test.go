package support

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Native Windows tests exercise the private handler in memory: production never
// exposes it on a TCP listener. The Unix socket itself is tested on Linux/macOS.
type operatorTestRoundTripper struct{ handler http.Handler }

func (rt operatorTestRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	rt.handler.ServeHTTP(w, req)
	return w.Result(), nil
}

func testOperatorTransport(relay *Relay, c Credentials) (*Transport, error) {
	return NewTransport("https://operator.example.test/support/v1", c, false,
		&http.Client{Transport: operatorTestRoundTripper{relay.OperatorHandler()}})
}

func TestPublicHTTPSRefusesOperatorWithValidAccessCode(t *testing.T) {
	relay := NewRelay()
	defer relay.Close()
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	c := NewCredentials()
	owner, _ := NewTransport(server.URL+"/support/v1", c, true, server.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := owner.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	op, _ := NewTransport(server.URL+"/support/v1", c, false, server.Client())
	for _, action := range []struct{ method, path string }{
		{"POST", "/send"}, {"GET", "/receive"}, {"DELETE", ""},
	} {
		_, status, err := op.request(ctx, action.method, "/sessions/"+c.ID+action.path, nil, 0)
		if err != nil || status != 403 {
			t.Fatalf("public %s: %d %v", action.method, status, err)
		}
	}
	relay.mu.Lock()
	peer := relay.sessions[c.ID].peer
	relay.mu.Unlock()
	if peer != "" {
		t.Fatal("public request claimed the operator session")
	}
}

func TestPrivateUnixSocketEncryptedExchange(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix gateway transport")
	}
	relay := NewRelay()
	defer relay.Close()
	// macOS sockaddr_un is shorter than testing.T's default temporary path.
	dir, err := os.MkdirTemp("/tmp", "as-operator-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "support.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(socket, 0600); err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: relay.OperatorHandler()}
	go server.Serve(listener)
	defer server.Close()
	public := httptest.NewTLSServer(relay)
	defer public.Close()
	c := NewCredentials()
	owner, _ := NewTransport(public.URL+"/support/v1", c, true, public.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := owner.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	transport, err := NewOperatorTransport(socket, c)
	if err != nil {
		t.Fatal(err)
	}
	doctor, err := NewDoctor(transport, c)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, owner, c, &Engine{Host: &fakeHost{}, Audit: &memoryAudit{}}) }()
	response, err := doctor.Call(ctx, "capabilities", Arguments{})
	if err != nil || response.Result.Status != "ok" || len(response.Tools) < 20 {
		t.Fatalf("private exchange: %v", err)
	}
	owner.Close(ctx)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("revoke did not wake device")
	}
	if _, err := NewOperatorTransport("relative.sock", c); err == nil {
		t.Fatal("relative socket accepted")
	}
	// HTTP proxy environment must never change the private socket transport.
	if transport.client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("operator honors proxy environment")
	}
	res, err := transport.client.Get("http://support.local/support/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(body), `"protocol":1`) {
		t.Fatal("private health")
	}
}
