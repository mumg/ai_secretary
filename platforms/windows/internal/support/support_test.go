package support

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func fixtureDir(t *testing.T) string {
	t.Helper()
	p := t.TempDir()
	real, e := filepath.EvalSymlinks(p)
	if e != nil {
		t.Fatal(e)
	}
	return real
}
func TestCipherRejectsReplayTamperingRoleAndSession(t *testing.T) {
	c := NewCredentials()
	if parsed, e := ParseCode(c.Code()); e != nil || parsed.Key != c.Key || parsed.Owner != "" {
		t.Fatal("access code roundtrip or owner isolation")
	}
	sender, _ := NewCipher(c, "commands")
	p, e := sender.Seal([]byte("synthetic"))
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"valid", "role", "session", "tampered", "sequence"} {
		t.Run(kind, func(t *testing.T) {
			other := c
			direction := "commands"
			packet := p
			packet.Ciphertext = append([]byte(nil), p.Ciphertext...)
			switch kind {
			case "role":
				direction = "results"
			case "session":
				other.ID = NewCredentials().ID
			case "tampered":
				packet.Ciphertext[5] ^= 1
			case "sequence":
				packet.Sequence++
			}
			receiver, _ := NewCipher(other, direction)
			data, e := receiver.Open(packet)
			if kind == "valid" {
				if e != nil || string(data) != "synthetic" {
					t.Fatal(e)
				}
				if _, e = receiver.Open(packet); e == nil {
					t.Fatal("replay accepted")
				}
			} else if e == nil {
				t.Fatal("invalid packet accepted")
			}
		})
	}
	if bytes.Contains(p.Ciphertext, []byte("synthetic")) {
		t.Fatal("plaintext packet")
	}
}

type memoryAudit struct {
	mu      sync.Mutex
	records []any
	fail    bool
}

func (a *memoryAudit) Append(kind string, value any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fail {
		return errors.New("synthetic audit failure")
	}
	a.records = append(a.records, value)
	return nil
}

type fakeHost struct {
	repairs int
	poison  bool
}

func (h *fakeHost) Probe(ctx context.Context, name string, target int) Result {
	if h.poison {
		return Result{Status: "ok", Metrics: map[string]int64{"synthetic_private_message": 1}}
	}
	if name == "capabilities" {
		return report(map[string]int64{"windows": 1})
	}
	return report(map[string]int64{})
}
func (h *fakeHost) Repair(context.Context, string, int) Result {
	h.repairs++
	return report(map[string]int64{"applied": 1, "verified": 1})
}
func command(id uint64, name string, args Arguments) []byte {
	b, _ := json.Marshal(Command{id, name, args})
	return b
}
func TestEngineRejectsUntrustedInputsAndFailClosesBeforeRepair(t *testing.T) {
	host := &fakeHost{}
	audit := &memoryAudit{}
	engine := &Engine{Host: host, Audit: audit}
	for i, raw := range []string{`{"id":1,"tool":"shell","arguments":{}}`, `{"id":2,"tool":"services","arguments":{"target":99}}`, `{"id":3,"tool":"services","arguments":{"path":"synthetic-private-path"}}`, `{"id":4,"tool":"ports","arguments":{"url":"https://example.invalid"}}`, `{"id":5,"tool":"services","arguments":{"target":-1}}`, `{"id":6,"tool":"ports","arguments":{"apply":true}}`} {
		r, e := engine.Execute(context.Background(), []byte(raw))
		if e == nil && r.Result.Status != "invalid_request" {
			t.Fatal("unsafe input accepted", i)
		}
	}
	r, e := engine.Execute(context.Background(), command(7, "service_restart", Arguments{Target: 1, Apply: true}))
	if e != nil || r.Result.Status != "denied" || host.repairs != 0 {
		t.Fatal("repair allowed without permission")
	}
	engine.AllowRepairs = true
	audit.fail = true
	if _, e = engine.Execute(context.Background(), command(8, "service_restart", Arguments{Target: 1, Apply: true})); e == nil || host.repairs != 0 {
		t.Fatal("repair ran without audit")
	}
	audit.fail = false
	raw := command(9, "service_restart", Arguments{Target: 1, Apply: true})
	if _, e = engine.Execute(context.Background(), raw); e != nil {
		t.Fatal(e)
	}
	if _, e = engine.Execute(context.Background(), raw); e != nil || host.repairs != 1 {
		t.Fatal("replayed repair")
	}
	host.poison = true
	if _, e = engine.Execute(context.Background(), command(10, "api", Arguments{})); e == nil {
		t.Fatal("unknown output field left utility")
	}
	if _, e = engine.Execute(context.Background(), command(11, "snapshot", Arguments{})); e == nil {
		t.Fatal("snapshot bypassed privacy filter")
	}
}
func TestEndToEndRelayRetainsNoPlaintextAndClosesOnRevoke(t *testing.T) {
	relay := NewRelay()
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	c := NewCredentials()
	device, e := NewTransport(server.URL+"/support/v1", c, true, server.Client())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e = device.Register(ctx, c); e != nil {
		t.Fatal(e)
	}
	operator, _ := ParseCode(c.Code())
	client, e := NewTransport(server.URL+"/support/v1", operator, false, server.Client())
	if e != nil {
		t.Fatal(e)
	}
	doctor, e := NewDoctor(client, operator)
	if e != nil {
		t.Fatal(e)
	}
	audit := &memoryAudit{}
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, device, c, &Engine{Host: &fakeHost{}, Audit: audit}) }()
	r, e := doctor.Call(ctx, "capabilities", Arguments{})
	if e != nil || r.Result.Status != "ok" || len(r.Tools) < 20 {
		t.Fatal("relay exchange failed", r, e)
	}
	relay.mu.Lock()
	stored, _ := json.Marshal(relay.sessions[c.ID].doctor.last)
	relay.mu.Unlock()
	if bytes.Contains(stored, []byte("capabilities")) || bytes.Contains(stored, []byte("protocol")) || bytes.Contains(stored, []byte(c.Key)) {
		t.Fatal("relay retained plaintext")
	}
	// A second operator cannot steal the active session even with the same code.
	second, _ := NewTransport(server.URL+"/support/v1", operator, false, server.Client())
	packet, _ := NewCipher(operator, "commands")
	p, _ := packet.Seal(command(1, "capabilities", Arguments{}))
	if second.Send(ctx, p) == nil {
		t.Fatal("second operator attached")
	}
	device.Close(ctx)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("device did not stop")
	}
}
func TestRelayExpiryBoundsAuthenticationAndReliableDelivery(t *testing.T) {
	relay := NewRelay()
	now := time.Now()
	relay.Now = func() time.Time { return now }
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	c := NewCredentials()
	owner, _ := NewTransport(server.URL+"/support/v1", c, true, server.Client())
	ctx := context.Background()
	if e := owner.Register(ctx, c); e != nil {
		t.Fatal(e)
	}
	op, _ := NewTransport(server.URL+"/support/v1", c, false, server.Client())
	cipher, _ := NewCipher(c, "commands")
	p, _ := cipher.Seal(command(1, "api", Arguments{}))
	if e := op.Send(ctx, p); e != nil {
		t.Fatal(e)
	}
	if e := op.Send(ctx, p); e != nil {
		t.Fatal("lost HTTP acknowledgement retry failed", e)
	}
	first, e := owner.Receive(ctx, 0)
	if e != nil {
		t.Fatal(e)
	}
	again, e := owner.Receive(ctx, 0)
	if e != nil || !bytes.Equal(first.Ciphertext, again.Ciphertext) {
		t.Fatal("unacknowledged delivery disappeared")
	}
	bad := c
	bad.Owner = NewCredentials().Owner
	intruder, _ := NewTransport(server.URL+"/support/v1", bad, true, server.Client())
	if _, status, e := intruder.request(ctx, "GET", "/sessions/"+c.ID+"/receive", nil, 0); e != nil || status != 401 {
		t.Fatal("bad token accepted", status, e)
	}
	now = now.Add(31 * time.Minute)
	if _, e := owner.Receive(ctx, 0); e == nil {
		t.Fatal("expired session active")
	}
}
func TestAuditContainsCompleteExchangeAndHashChain(t *testing.T) {
	a, e := NewAudit(fixtureDir(t))
	if e != nil {
		t.Fatal(e)
	}
	raw := command(1, "api", Arguments{})
	if e = a.Append("received", raw); e != nil {
		t.Fatal(e)
	}
	if e = a.Append("result", Response{ID: 1, Result: report(map[string]int64{"live": 1})}); e != nil {
		t.Fatal(e)
	}
	a.Close()
	b, e := os.ReadFile(a.Path)
	if e != nil {
		t.Fatal(e)
	}
	if VerifyAudit(bytes.NewReader(b)) != nil {
		t.Fatal("audit verification failed")
	}
	damaged := bytes.Replace(b, []byte(`"live":1`), []byte(`"live":0`), 1)
	if VerifyAudit(bytes.NewReader(damaged)) == nil {
		t.Fatal("audit tampering accepted")
	}
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	if len(lines) != 2 {
		t.Fatal("incomplete audit")
	}
	var first, second struct {
		Record struct {
			Sequence uint64 `json:"sequence"`
			Previous string `json:"previous"`
		} `json:"record"`
		Hash string `json:"sha256"`
	}
	json.Unmarshal(lines[0], &first)
	json.Unmarshal(lines[1], &second)
	if second.Record.Previous != first.Hash || first.Record.Sequence != 1 || second.Record.Sequence != 2 {
		t.Fatal("broken chain")
	}
	if a.Append("after_close", nil) == nil {
		t.Fatal("audit failure ignored")
	}
}
func TestPrivateHTTPBodiesAndLogsNeverEscape(t *testing.T) {
	private := "SYNTHETIC_PRIVATE_NAME synthetic@example.test secret-model-key Synthetic private message"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok","version":"`+private+`","database_schema_version":92,"message":"`+private+`","body":"`+private+`"}`)
	}))
	defer server.Close()
	_, port, _ := strings.Cut(server.URL, "127.0.0.1:")
	var p int
	fmt.Sscan(port, &p)
	data := fixtureDir(t)
	os.Mkdir(filepath.Join(data, "logs"), 0700)
	os.WriteFile(filepath.Join(data, "logs", "api.log"), []byte(private+" context deadline exceeded\n"+private), 0600)
	h := NewLocalHost(fixtureDir(t), data)
	h.Options.APIPort = p
	for _, name := range []string{"api", "logs", "installation", "storage", "certificates", "ui"} {
		r := h.Probe(context.Background(), name, 0)
		tool, _ := definition(name)
		if !validResult(tool, r) {
			t.Fatal("invalid projection", name, r)
		}
		b, _ := json.Marshal(r)
		if strings.Contains(string(b), private) || strings.Contains(string(b), "example.test") {
			t.Fatal("private data escaped", name)
		}
	}
}
func TestPathsRejectSymlinksAndReadLimits(t *testing.T) {
	root := fixtureDir(t)
	outside := fixtureDir(t)
	os.WriteFile(filepath.Join(outside, "secret"), []byte("synthetic"), 0600)
	if e := os.Symlink(outside, filepath.Join(root, "link")); e == nil {
		if _, e = readLocal(root, "link/secret", 1024); e == nil {
			t.Fatal("followed symlink")
		}
	}
	os.WriteFile(filepath.Join(root, "large"), make([]byte, 2048), 0600)
	if _, e := readLocal(root, "large", 1024); e == nil {
		t.Fatal("unbounded read")
	}
	if _, e := readLocal(root, "../secret", 1024); e == nil {
		t.Fatal("path traversal")
	}
}
