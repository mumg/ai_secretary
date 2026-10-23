package support

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeDiagnosticLog(t *testing.T, data, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(data, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "logs", name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDiagnosticLogProjectionRetainsURLsWithoutExportingContent(t *testing.T) {
	private := "SYNTHETIC_PRIVATE_BODY"
	raw := map[string]any{
		"time": "2026-01-01T10:00:00+03:00", "level": "ERROR", "component": "server", "msg": "LLM request failed",
		"error": "POST https://synthetic-user:synthetic-password@llm.example.invalid/v1/chat/completions?api_key=synthetic-token&page=2#access_token=synthetic-fragment: context deadline exceeded " + private,
		"body":  private, "prompt": private, "response": private, "subject": private, "source_id": private,
		"name": "Synthetic Person", "email": "synthetic@example.invalid", "path": `C:\Users\Synthetic\private.txt`,
		"request":     map[string]any{"messages": []any{map[string]any{"content": private}}},
		"http_status": 504, "duration_ms": 60000, "model": private,
	}
	b, _ := json.Marshal(raw)
	e := projectLog(b, "application.jsonl", 10, "application")
	if e.Time != "2026-01-01T07:00:00Z" || e.Level != "ERROR" || e.Component != "api" || e.Event != "LLM request failed" || e.Error != "timeout" || e.Metrics["http_status"] != 504 || len(e.URLs) != 1 || !strings.HasPrefix(e.URLs[0], "https://llm.example.invalid/v1/chat/completions?") || !strings.Contains(e.URLs[0], "page=2") {
		t.Fatal("lost technical evidence", e)
	}
	out, _ := json.Marshal(e)
	for _, value := range []string{private, "synthetic-user", "synthetic-password", "synthetic-token", "synthetic-fragment", "Synthetic Person", "synthetic@example", "private.txt"} {
		if bytes.Contains(out, []byte(value)) {
			t.Fatalf("private value escaped: %s", value)
		}
	}
	if !validLogPage([]LogEntry{e}) {
		t.Fatal("projection rejected its own output")
	}
	unknown := projectLog([]byte(`{"msg":"SYNTHETIC_PRIVATE_BODY","body":"SYNTHETIC_PRIVATE_BODY","output":"SYNTHETIC_PRIVATE_BODY","component":"SYNTHETIC_PRIVATE_BODY","level":"SYNTHETIC_PRIVATE_BODY"}`), "api.log", 0, "api")
	if unknown.Event != "unclassified log record" || unknown.Level != "UNKNOWN" || unknown.Component != "api" {
		t.Fatal(unknown)
	}
	encoded, _ := json.Marshal(unknown)
	if bytes.Contains(encoded, []byte(private)) {
		t.Fatal("unknown record escaped")
	}
	plugin := projectLog([]byte(`{"msg":"plugin output","output":"{\"event\":\"source sync failed\",\"url\":\"https://source.example.invalid/api/chats?page=3\",\"body\":\"SYNTHETIC_PRIVATE_BODY\",\"http_status\":401}"}`), "application.jsonl", 0, "application")
	if plugin.Event != "source sync failed" || len(plugin.URLs) != 1 || plugin.Metrics["http_status"] != 401 {
		t.Fatal("plugin envelope lost", plugin)
	}
	plain := projectLog([]byte("2026-01-01T07:00:00Z ERROR ECONNREFUSED https://local.example.invalid/health/live SYNTHETIC_PRIVATE_BODY"), "api.log", 0, "api")
	if plain.Time != "2026-01-01T07:00:00Z" || plain.Level != "ERROR" || plain.Error != "connection_refused" || len(plain.URLs) != 1 || !validLogPage([]LogEntry{plain}) {
		t.Fatal("lost unstructured technical evidence", plain)
	}
}

func TestDiagnosticURLsKeepAddressesAndRemoveEmbeddedSecrets(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"https://source.example.invalid/api/chats/123", "https://source.example.invalid/api/chats/123"},
		{"http://127.0.0.1:1234/v1/models?page=2&limit=30", "http://127.0.0.1:1234/v1/models?limit=30&page=2"},
		{"https://name:password@example.invalid/api?token=SECRET&message=PRIVATE&custom=UNKNOWN#SECRET", "https://example.invalid/api?redacted=REDACTED"},
		{"https://example.invalid/token/short-secret?X-Amz-Signature=SECRET", "https://example.invalid/token/REDACTED?redacted=REDACTED"},
		{"https://example.invalid/eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJzZWNyZXQifQ.signature", "https://example.invalid/REDACTED"},
		{"/api/v1/chats?offset=10&refresh_token=SECRET", "/api/v1/chats?offset=10&redacted=REDACTED"},
		{"file:///Users/Synthetic/private.txt", ""}, {"javascript:alert(1)", ""},
		{"https://example.invalid/\x1b[31m", ""}, {"https://example.invalid/\u202eprivate", ""},
		{"https://example.invalid/?token=%xx", "https://example.invalid/?redacted=REDACTED"},
	} {
		if got := sanitizedLogURL(tc.raw); got != tc.want {
			t.Errorf("URL projection: %q != %q", got, tc.want)
		}
		if tc.want != "" && sanitizedLogURL(tc.want) != tc.want {
			t.Error("noncanonical URL", tc.want)
		}
	}
}

func TestLogPagesUseBoundedSnapshotAndDoNotFollowPaths(t *testing.T) {
	h := NewLocalHost(fixtureDir(t), fixtureDir(t))
	var log strings.Builder
	for i := 0; i < 12; i++ {
		fmt.Fprintf(&log, "{\"time\":\"2026-01-01T00:00:%02dZ\",\"level\":\"INFO\",\"msg\":\"HTTP server started\"}\n", i)
	}
	writeDiagnosticLog(t, h.Data, "application.jsonl", log.String())
	if _, r := h.ReadLogs(context.Background(), 0, 1); r.Status != "unavailable" {
		t.Fatal("page without snapshot", r)
	}
	first, r := h.ReadLogs(context.Background(), 0, 0)
	if r.Status != "ok" || len(first) != logPageSize || r.Metrics["records"] != 12 || r.Metrics["has_more"] != 1 {
		t.Fatal(r, first)
	}
	writeDiagnosticLog(t, h.Data, "application.jsonl", "{\"msg\":\"HTTP server started\"}\n")
	next, r := h.ReadLogs(context.Background(), 0, 1)
	if len(next) != logPageSize || r.Metrics["records"] != 12 || next[0].Time != "2026-01-01T00:00:04Z" {
		t.Fatal("snapshot changed after file rotation", r, next)
	}
	_, r = h.ReadLogs(context.Background(), 0, 0)
	if r.Metrics["records"] != 1 {
		t.Fatal("page zero did not refresh")
	}
	writeDiagnosticLog(t, h.Data, "application.jsonl", strings.Repeat("SYNTHETIC_PRIVATE_BODY", 70000)+"\n"+strings.Repeat("{\"msg\":\"HTTP server started\"}\n", 300)+"{\"msg\":\"incomplete")
	_, r = h.ReadLogs(context.Background(), 0, 0)
	if r.Metrics["records"] != logMaxRecords || r.Metrics["scan_limited"] != 1 {
		t.Fatal("unbounded scan", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, r := h.ReadLogs(ctx, 0, 0); r.Status != "unavailable" {
		t.Fatal("cancel ignored")
	}
	for _, args := range [][2]int{{-1, 0}, {8, 0}, {0, -1}, {0, logMaxPages}} {
		if _, r := h.ReadLogs(context.Background(), args[0], args[1]); r.Status != "invalid_request" {
			t.Fatal("invalid range accepted")
		}
	}
	outside := filepath.Join(fixtureDir(t), "outside.log")
	os.WriteFile(outside, []byte("SECRET\n"), 0600)
	link := filepath.Join(h.Data, "logs", "api.log")
	if err := os.Symlink(outside, link); err == nil {
		if _, r := h.ReadLogs(context.Background(), 1, 0); r.Metrics["files_scanned"] != 0 {
			t.Fatal("followed an outside log")
		}
	}
}

type injectedLogHost struct {
	fakeHost
	entries []LogEntry
}

func (h *injectedLogHost) ReadLogs(context.Context, int, int) ([]LogEntry, Result) {
	return h.entries, report(nil)
}

func TestLogCommandRejectsUnprojectedOutputAndNonLogArguments(t *testing.T) {
	good := LogEntry{File: "api.log", Component: "api", Level: "ERROR", Event: "technical error", URLs: []string{"https://example.invalid/api"}}
	for _, mutate := range []func(*LogEntry){
		func(e *LogEntry) { e.Event = "SYNTHETIC_PRIVATE_BODY" }, func(e *LogEntry) { e.File = "../private.txt" },
		func(e *LogEntry) { e.URLs = []string{"https://user:password@example.invalid/api"} },
		func(e *LogEntry) { e.Metrics = map[string]int64{"private_record_id": 1} },
		func(e *LogEntry) { e.Time = "SYNTHETIC_PRIVATE_BODY" }, func(e *LogEntry) { e.Error = "SYNTHETIC_PRIVATE_BODY" },
	} {
		bad := good
		mutate(&bad)
		e := &Engine{Host: &injectedLogHost{entries: []LogEntry{bad}}, Audit: &memoryAudit{}}
		if _, err := e.Execute(context.Background(), command(1, "log_read", Arguments{})); err == nil {
			t.Fatal("unprojected host output accepted")
		}
	}
	e := &Engine{Host: &injectedLogHost{entries: []LogEntry{good}}, Audit: &memoryAudit{}}
	for i, cmd := range []struct {
		tool string
		args Arguments
	}{{"log_read", Arguments{Apply: true}}, {"log_read", Arguments{Page: logMaxPages}}, {"log_read", Arguments{Revision: 1}}, {"api", Arguments{Page: 1}}} {
		r, err := e.Execute(context.Background(), command(uint64(i+1), cmd.tool, cmd.args))
		if err != nil || r.Result.Status != "invalid_request" {
			t.Fatal("invalid log arguments accepted", r, err)
		}
	}
	tool, _ := definition("log_read")
	if InputSchema(tool)["properties"].(map[string]any)["page"] == nil {
		t.Fatal("pagination not discoverable")
	}
}

func TestDiagnosticLogsReachDoctorEncryptedAndRemainReadableInAudit(t *testing.T) {
	h := NewLocalHost(fixtureDir(t), fixtureDir(t))
	writeDiagnosticLog(t, h.Data, "application.jsonl", "{\"msg\":\"source sync failed\",\"level\":\"ERROR\",\"url\":\"https://source.example.invalid/api?token=SYNTHETIC_SECRET\",\"error\":\"connection refused SYNTHETIC_PRIVATE_BODY\",\"body\":\"SYNTHETIC_PRIVATE_BODY\"}\n")
	relay := NewRelay()
	defer relay.Close()
	server := httptest.NewTLSServer(relay)
	defer server.Close()
	c := NewCredentials()
	device, _ := NewTransport(server.URL+"/support/v1", c, true, server.Client())
	operator, _ := testOperatorTransport(relay, c)
	doctor, _ := NewDoctor(operator, c)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := device.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	var console bytes.Buffer
	audit, err := NewAudit(fixtureDir(t), &console)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	done := make(chan error, 1)
	go func() { done <- RunDevice(ctx, device, c, &Engine{Host: h, Audit: audit}) }()
	r, err := doctor.Call(ctx, "log_read", Arguments{})
	if err != nil || r.Result.Status != "ok" || len(r.Logs) != 1 || r.Logs[0].Error != "connection_refused" || len(r.Logs[0].URLs) != 1 {
		t.Fatal("log export failed", r, err)
	}
	relay.mu.Lock()
	wire, _ := json.Marshal(relay.sessions[c.ID].doctor.last)
	relay.mu.Unlock()
	if bytes.Contains(wire, []byte("source.example.invalid")) || bytes.Contains(wire, []byte("source sync failed")) {
		t.Fatal("relay retained plaintext logs")
	}
	device.Close(ctx)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("device did not stop")
	}
	disk, _ := os.ReadFile(audit.Path)
	for _, b := range [][]byte{console.Bytes(), disk} {
		if !bytes.Contains(b, []byte("source.example.invalid")) || bytes.Contains(b, []byte("SYNTHETIC_SECRET")) || bytes.Contains(b, []byte("SYNTHETIC_PRIVATE_BODY")) {
			t.Fatal("audit missing public URL or contains private data")
		}
	}
	if VerifyAudit(bytes.NewReader(disk)) != nil {
		t.Fatal("invalid audit chain")
	}
}

func FuzzDiagnosticURLCanonicalProjection(f *testing.F) {
	for _, seed := range []string{"https://example.invalid/api?page=2&token=secret", "/api/v1/test", "http://user:password@example.invalid/token/secret", "https://example.invalid/%25%2f"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		if clean := sanitizedLogURL(raw); clean != "" && sanitizedLogURL(clean) != clean {
			t.Fatal("noncanonical URL projection")
		}
	})
}
