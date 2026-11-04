package support

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"github.com/mumg/ai_secretary/windows/internal/setup"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotComparisonAndCatalogAreContentClosed(t *testing.T) {
	host := &fakeHost{}
	engine := &Engine{Host: host, Audit: &memoryAudit{}}
	ctx := context.Background()
	r, e := engine.Execute(ctx, command(1, "compare", Arguments{}))
	if e != nil || r.Result.Status != "unavailable" {
		t.Fatal("comparison without baseline", r, e)
	}
	r, e = engine.Execute(ctx, command(2, "snapshot", Arguments{}))
	if e != nil || r.Result.Status != "ok" {
		t.Fatal(r, e)
	}
	r, e = engine.Execute(ctx, command(3, "compare", Arguments{}))
	if e != nil || r.Result.Metrics["changed_metrics"] != 0 || r.Result.Metrics["baseline_present"] != 1 {
		t.Fatal(r, e)
	}
	tools := Catalog()
	tools[0].Metrics[0] = "private-field"
	if Catalog()[0].Metrics[0] == "private-field" {
		t.Fatal("mutable shared catalog")
	}
}
func TestLocalCertificateProbeUsesRealSyntheticInstallerCertificates(t *testing.T) {
	data := fixtureDir(t)
	if e := setup.CreateCertificates(data); e != nil {
		t.Fatal(e)
	}
	h := NewLocalHost(fixtureDir(t), data)
	r := h.Probe(context.Background(), "certificates", 0)
	if r.Metrics["ca_valid"] != 1 || r.Metrics["key_matches"] != 1 || r.Metrics["client_valid"] != 1 || r.Metrics["client_trusted"] != 1 {
		t.Fatal("certificate checks failed", r)
	}
	b, e := os.ReadFile(filepath.Join(data, "certificates", "client-ca.pem"))
	if e != nil {
		t.Fatal(e)
	}
	block, _ := pem.Decode(b)
	cert, e := x509.ParseCertificate(block.Bytes)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(r)
	if bytes.Contains(raw, []byte(cert.Subject.CommonName)) {
		t.Fatal("certificate identity escaped")
	}
	os.WriteFile(filepath.Join(data, "certificates", "client-password.txt"), []byte("synthetic-wrong-password"), 0600)
	r = h.Probe(context.Background(), "certificates", 0)
	if r.Metrics["client_valid"] != 0 {
		t.Fatal("invalid client password was accepted")
	}
}

func TestSyntheticModelProbeNeverEchoesProviderContentAndDetectsBrokenStreams(t *testing.T) {
	for _, tc := range []struct {
		name, provider, body string
		valid                bool
	}{
		{"compatible", "lmstudio", "data: {\"choices\":[{\"delta\":{\"reasoning\":\"SYNTHETIC_PRIVATE\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"{\\\"support_ok\\\":true}\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", true},
		{"ollama", "ollama", "{\"message\":{\"thinking\":\"SYNTHETIC_PRIVATE\",\"content\":\"{\\\"support_ok\\\":true}\"},\"done\":true}\n", true},
		{"invalid", "lmstudio", "data: SYNTHETIC_PRIVATE\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"{\\\"support_ok\\\":true}\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", false},
		{"error", "lmstudio", "data: {\"error\":{\"message\":\"SYNTHETIC_PRIVATE\"}}\n\ndata: [DONE]\n\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			h := NewLocalHost(fixtureDir(t), fixtureDir(t))
			r := h.syntheticLLM(context.Background(), tc.provider, server.URL, "synthetic-model", "", 16384, 1)
			if (r.Status == "ok") != tc.valid {
				t.Fatal("probe validity", r)
			}
			b, _ := json.Marshal(r)
			if bytes.Contains(b, []byte("SYNTHETIC_PRIVATE")) {
				t.Fatal("provider content escaped")
			}
			tool, _ := definition("llm_probe")
			if !validResult(tool, r) {
				t.Fatal("invalid model result schema")
			}
		})
	}
}

func TestLegacyStorageContractOmitsNewApplicationProbeMetrics(t *testing.T) {
	h := NewLocalHost(fixtureDir(t), fixtureDir(t))
	result := h.Probe(context.Background(), "storage", 0)
	tool, ok := definition("storage")
	if !ok || !validResult(tool, result) {
		t.Fatal("legacy storage result changed", result)
	}
	if _, present := result.Metrics["cleanup_failed"]; present {
		t.Fatal("new application metric leaked into the Support protocol")
	}
}
