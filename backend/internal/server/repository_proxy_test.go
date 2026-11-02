package server

import (
	"context"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

func TestRepositoryAdapterUsesConfiguredProxyWithoutLeakingProxyCredentials(t *testing.T) {
	var connections atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			t.Error("Proxy credential reached repository")
		}
		_, _ = io.WriteString(w, "repository-ok")
	}))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Header.Get("Proxy-Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("synthetic:proxy-secret")) {
			http.Error(w, "Denied", 407)
			return
		}
		connections.Add(1)
		remote, err := net.Dial("tcp", r.Host)
		if err != nil {
			http.Error(w, "Unavailable", 502)
			return
		}
		local, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			remote.Close()
			return
		}
		defer local.Close()
		defer remote.Close()
		_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = buffer.Flush()
		done := make(chan struct{})
		go func() { _, _ = io.Copy(remote, buffer); remote.Close(); close(done) }()
		_, _ = io.Copy(local, remote)
		local.Close()
		<-done
	}))
	defer proxy.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	address, cleanup, err := repositoryProxy(ctx, origin.URL, "custom", gatewaylink.ProxySettings{URL: proxy.URL, Username: "synthetic", Password: "proxy-secret", AuthMode: "basic"})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if strings.Contains(address, "proxy-secret") {
		t.Fatal("Corporate proxy secret exposed to adapter")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	ca := filepath.Join(t.TempDir(), "synthetic-ca.pem")
	check(os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: origin.Certificate().Raw}), 0600))
	command := exec.CommandContext(ctx, node, "--input-type=module", "--eval", "try{const r=await fetch(process.argv[1]);console.log(await r.text())}catch(e){console.error(e.message);process.exitCode=1}", origin.URL)
	command.Env = []string{"HTTP_PROXY=" + address, "HTTPS_PROXY=" + address, "NO_PROXY=", "NODE_USE_ENV_PROXY=1", "NODE_EXTRA_CA_CERTS=" + ca}
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "repository-ok" || connections.Load() == 0 {
		t.Fatalf("Repository adapter bypassed or failed the proxy: %v %q connections=%d", err, output, connections.Load())
	}
}
