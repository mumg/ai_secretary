package support

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"
)

type gatewayContractTransport struct{ base http.RoundTripper }

func (rt gatewayContractTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	copy := req.Clone(req.Context())
	copy.Host = "example.com"
	return rt.base.RoundTrip(copy)
}

// Started by the gateway's test with a disposable HTTPS server and Unix socket.
// No installed application, user database or application logs are inspected.
func TestExternalGatewayProtocol(t *testing.T) {
	endpoint := os.Getenv("SUPPORT_GATEWAY_TEST_URL")
	if endpoint == "" {
		t.Skip("gateway contract fixture not configured")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || net.ParseIP(u.Hostname()) == nil || !net.ParseIP(u.Hostname()).IsLoopback() {
		t.Fatal("contract fixture must be loopback HTTPS")
	}
	cert, err := os.ReadFile(os.Getenv("SUPPORT_GATEWAY_TEST_CA"))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(cert) {
		t.Fatal("synthetic CA")
	}
	httpTransport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "example.com", MinVersion: tls.VersionTLS13}}
	defer httpTransport.CloseIdleConnections()
	client := &http.Client{Transport: gatewayContractTransport{httpTransport}}
	c := NewCredentials()
	owner, err := NewTransport(endpoint+"/support/v1", c, true, client)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := owner.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	public, err := NewTransport(endpoint+"/support/v1", c, false, client)
	if err != nil {
		t.Fatal(err)
	}
	if _, status, err := public.request(ctx, "DELETE", "/sessions/"+c.ID, nil, 0); err != nil || status != 403 {
		t.Fatal("public operator was not rejected")
	}
	private, err := NewOperatorTransport(os.Getenv("SUPPORT_GATEWAY_TEST_SOCKET"), c)
	if err != nil {
		t.Fatal(err)
	}
	doctor, err := NewDoctor(private, c)
	if err != nil {
		t.Fatal(err)
	}
	audit := &memoryAudit{}
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, owner, c, &Engine{Host: &fakeHost{}, Audit: audit}) }()
	for _, tool := range []string{"capabilities", "snapshot", "service_restart"} {
		args := Arguments{}
		if tool == "service_restart" {
			args = Arguments{Target: 4, Apply: true}
		}
		response, err := doctor.Call(ctx, tool, args)
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		if tool == "service_restart" && response.Result.Status != "denied" {
			t.Fatal("repair without local permission")
		}
		if tool != "service_restart" && response.Result.Status != "ok" {
			t.Fatal("unexpected synthetic result")
		}
	}
	owner.Close(ctx)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("revocation did not stop device")
	}
	audit.mu.Lock()
	defer audit.mu.Unlock()
	if len(audit.records) < 9 {
		t.Fatal("incomplete local audit")
	}
}
