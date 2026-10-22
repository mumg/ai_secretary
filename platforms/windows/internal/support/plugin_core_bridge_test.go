package support

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"
)

// Invoked only by the backend's isolated fixture test. The actual core serves
// its catalog and source-scoped SQL results; the utility uses the encrypted
// relay and the same private operator transport as the diagnostic CLI.
func TestCorePluginAPIEncryptedBridge(t *testing.T) {
	address := os.Getenv("SUPPORT_CORE_TEST_URL")
	if address == "" {
		t.Skip("invoked by core synthetic fixture")
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
		t.Fatal("fixture must be local")
	}
	_, port, _ := net.SplitHostPort(u.Host)
	h := NewLocalHost(fixtureDir(t), fixtureDir(t))
	h.Options.APIPort, _ = strconv.Atoi(port)
	relay := NewRelay()
	defer relay.Close()
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	c := NewCredentials()
	device, _ := NewTransport(server.URL+"/support/v1", c, true, server.Client())
	operator, _ := testOperatorTransport(relay, c)
	doctor, _ := NewDoctor(operator, c)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := device.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, device, c, &Engine{Host: h, Audit: &memoryAudit{}}) }()
	page, err := doctor.Call(ctx, "plugin_catalog", Arguments{})
	if err != nil || page.Result.Status != "ok" || len(page.Functions) != 4 {
		t.Fatal("real catalog failed", err, page.Result)
	}
	var groups DiagnosticFunction
	for _, function := range page.Functions {
		if function.ID == "groups" {
			groups = function
		}
	}
	if groups.Slot == 0 {
		t.Fatal("package group function missing")
	}
	r, err := doctor.Call(ctx, "plugin_check", Arguments{Target: groups.Slot, Revision: uint64(page.Result.Metrics["revision"])})
	if err != nil || r.Result.Status != "ok" || r.Result.Metrics["tracked_chats"] != 1 || r.Result.Metrics["messages"] != 1 {
		t.Fatal("real source result failed", err, r.Result)
	}
	plain, _ := json.Marshal(r)
	if bytes.Contains(plain, []byte("Synthetic imported message")) || bytes.Contains(plain, []byte("synthetic-access")) {
		t.Fatal("private fixture content exported")
	}
	relay.mu.Lock()
	wire, _ := json.Marshal(relay.sessions[c.ID].doctor.last)
	relay.mu.Unlock()
	if bytes.Contains(wire, []byte("tracked_chats")) || bytes.Contains(wire, []byte("source_slot")) {
		t.Fatal("relay retained plaintext")
	}
	device.Close(ctx)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("device did not stop")
	}
}
