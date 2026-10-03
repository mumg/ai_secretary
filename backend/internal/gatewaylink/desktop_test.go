package gatewaylink

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestDesktopTransportUsesGatewayAndRevocation(t *testing.T) {
	gateway := newTestGateway(t, false)
	dir := testEnrollment(t, gateway)
	startTestConnector(t, gateway, dir)
	id := "33333333-3333-4333-8333-333333333333"
	bundle, err := IssueDesktopIdentity(dir, id)
	if err != nil {
		t.Fatal(err)
	}
	transport, err := desktopTransportWithRoot(bundle, filepath.Join(filepath.Dir(dir), "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 10 * time.Second}
	response, err := client.Get("https://secretary.internal/api/v1/system/status")
	if err != nil {
		t.Fatal("desktop request did not cross the gateway", err)
	}
	data, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || !containsTest(data, `"transport":"gateway"`) {
		t.Fatalf("unexpected gateway response: %d %s", response.StatusCode, data)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "wss://secretary.internal/api/v1/realtime", &websocket.DialOptions{HTTPClient: client})
	if err != nil {
		t.Fatal("realtime did not cross the gateway", err)
	}
	if err := ws.Write(ctx, websocket.MessageText, []byte("ping")); err != nil {
		t.Fatal(err)
	}
	_, message, err := ws.Read(ctx)
	ws.CloseNow()
	if err != nil || string(message) != "ping" {
		t.Fatal("realtime echo failed", err, string(message))
	}
	if err := RevokeDesktopIdentity(dir, id); err != nil {
		t.Fatal(err)
	}
	transport.CloseIdleConnections()
	if response, err = client.Get("https://secretary.internal/api/v1/system/status"); err == nil {
		response.Body.Close()
		t.Fatal("revoked desktop reconnected")
	}
}

func containsTest(data []byte, text string) bool { return strings.Contains(string(data), text) }

func TestDesktopIdentityCanBeRevokedWithoutRevokingMobile(t *testing.T) {
	dir := t.TempDir()
	for name, usage := range map[string]x509.ExtKeyUsage{
		"client": x509.ExtKeyUsageClientAuth, "inner-client": x509.ExtKeyUsageClientAuth,
		"inner-server": x509.ExtKeyUsageServerAuth,
	} {
		cert, key, err := leaf(name+".internal", usage)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".crt"), cert, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".key"), key, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"gateway":"https://gateway.example.test","installation_id":"11111111-1111-1111-1111-111111111111"}`), 0600); err != nil {
		t.Fatal(err)
	}
	id := "22222222-2222-2222-2222-222222222222"
	bundle, err := IssueDesktopIdentity(dir, id)
	if err != nil || bundle.ID != id || bundle.Gateway != "https://gateway.example.test" {
		t.Fatal("identity not issued", err)
	}
	inner, _ := pem.Decode([]byte(bundle.InnerCert))
	mobile, _ := pem.Decode(mustReadTest(t, filepath.Join(dir, "inner-client.crt")))
	if err := VerifyInnerClient(dir, [][]byte{inner.Bytes}); err != nil {
		t.Fatal("desktop rejected", err)
	}
	if err := VerifyInnerClient(dir, [][]byte{mobile.Bytes}); err != nil {
		t.Fatal("mobile rejected", err)
	}
	if err := RevokeDesktopIdentity(dir, id); err != nil {
		t.Fatal(err)
	}
	if err := VerifyInnerClient(dir, [][]byte{inner.Bytes}); err == nil {
		t.Fatal("revoked desktop accepted")
	}
	if err := VerifyInnerClient(dir, [][]byte{mobile.Bytes}); err != nil {
		t.Fatal("revoking desktop revoked mobile", err)
	}
}

func mustReadTest(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
