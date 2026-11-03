package support

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"software.sslmate.com/src/go-pkcs12"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mumg/ai_secretary/windows/internal/setup"
)

type LocalHost struct {
	Root, Data            string
	Options               setup.Options
	Client                *http.Client
	pluginDiagnosticMu    sync.RWMutex
	pluginDiagnosticCache *pluginDiagnosticCatalog
	logMu                 sync.Mutex
	logSnapshots          map[int]*logSnapshot
}

func NewLocalHost(root, data string) *LocalHost {
	h := &LocalHost{Root: root, Data: data, Options: setup.DefaultOptions(), Client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if b, e := readLocal(data, "connection.json", 64<<10); e == nil {
		var o setup.Options
		if json.Unmarshal(b, &o) == nil {
			if v, e := o.Validate(); e == nil {
				h.Options = v
			}
		}
	}
	return h
}
func safePath(root, rel string) (string, error) {
	if root == "" || !localPath(root) || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrUnavailable
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return "", ErrUnavailable
	}
	p := filepath.Join(root, rel)
	current := p
	for {
		info, e := os.Lstat(current)
		if e == nil && unsafeLink(info) {
			return "", ErrUnavailable
		}
		if e != nil && !os.IsNotExist(e) {
			return "", ErrUnavailable
		}
		next := filepath.Dir(current)
		if next == current {
			break
		}
		current = next
	}
	return p, nil
}
func readLocal(root, rel string, limit int64) ([]byte, error) {
	p, e := safePath(root, rel)
	if e != nil {
		return nil, e
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, ErrUnavailable
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ErrUnavailable
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, ErrUnavailable
	}
	return b, nil
}
func present(root, rel string) int64 {
	p, e := safePath(root, rel)
	if e != nil {
		return 0
	}
	_, e = os.Stat(p)
	return boolean(e == nil)
}
func report(m map[string]int64) Result { return Result{Status: "ok", Metrics: m} }
func version(m map[string]int64, v string) {
	parts := regexp.MustCompile(`^(\d{1,5})\.(\d{1,5})\.(\d{1,5})(?:\+[a-zA-Z0-9.]+)?$`).FindStringSubmatch(v)
	if parts == nil {
		return
	}
	for i, k := range []string{"version_major", "version_minor", "version_patch"} {
		n, _ := strconv.ParseInt(parts[i+1], 10, 64)
		m[k] = n
	}
}
func (h *LocalHost) api() string { return fmt.Sprintf("http://127.0.0.1:%d", h.Options.APIPort) }
func (h *LocalHost) http(ctx context.Context, method, url string, body []byte, contentType string) (map[string]any, int, error) {
	req, e := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if e != nil {
		return nil, 0, ErrUnavailable
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	r, e := h.Client.Do(req)
	if e != nil {
		return nil, 0, ErrUnavailable
	}
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if e != nil {
		return nil, r.StatusCode, ErrUnavailable
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m, r.StatusCode, nil
}
func number(m map[string]any, k string) int64 {
	n, ok := m[k].(float64)
	if !ok || n < 0 || n > 1<<40 || n != float64(int64(n)) {
		return 0
	}
	return int64(n)
}
func (h *LocalHost) Probe(ctx context.Context, name string, target int) Result {
	switch name {
	case "integrity":
		return h.integrityProbe(ctx)
	case "processes":
		return processProbe(ctx, h.Root)
	case "capabilities":
		return report(map[string]int64{"protocol": Protocol, "windows": boolean(runtime.GOOS == "windows"), "elevated": boolean(elevated())})
	case "system":
		m := systemMetrics(h.Data)
		m["cpu_count"] = int64(runtime.NumCPU())
		m["architecture_bits"] = int64(strconv.IntSize)
		return report(m)
	case "installation":
		m := map[string]int64{"registered": boolean(installationRegistered(h.Root)), "data_present": present(h.Data, ".")}
		b, e := readLocal(h.Data, "installed.json", 64<<10)
		var installed struct {
			Version string `json:"version"`
		}
		if e == nil && json.Unmarshal(b, &installed) == nil {
			m["metadata_valid"] = 1
			version(m, installed.Version)
		}
		for _, f := range []string{"backend/improver.exe", "backend/web/assets/app.js", "parser/document-parser.exe", "postgres/bin/postgres.exe", "bin/node.exe", "embedding/desktop.cjs"} {
			m["required_files"]++
			if present(h.Root, filepath.FromSlash(f)) == 0 {
				m["missing_files"]++
			}
			if _, e := safePath(h.Root, filepath.FromSlash(f)); e != nil {
				m["unsafe_links"]++
			}
		}
		r := report(m)
		if m["registered"] == 0 || m["missing_files"] > 0 || m["metadata_valid"] == 0 {
			r.Status = "warning"
		}
		return r
	case "services":
		return serviceProbe(ctx, h.Root, target)
	case "ports":
		m := map[string]int64{}
		for k, p := range map[string]int{"api": h.Options.APIPort, "database": h.Options.DatabasePort, "parser": h.Options.ParserPort, "embedding": h.Options.EmbeddingPort} {
			conn, e := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", fmt.Sprintf("127.0.0.1:%d", p))
			m[k] = boolean(e == nil)
			if e == nil {
				conn.Close()
			}
		}
		return report(m)
	case "storage":
		m := map[string]int64{"data_present": present(h.Data, "."), "logs_present": present(h.Data, "logs"), "models_present": present(h.Data, "embedding"), "disk_free_mb": diskFree(h.Data)}
		b, e := readLocal(h.Data, "connection.json", 64<<10)
		var v setup.Options
		if e == nil && json.Unmarshal(b, &v) == nil {
			_, e = v.Validate()
			m["config_valid"] = boolean(e == nil)
		}
		write := h.StorageWriteProbe(ctx)
		if value, ok := write.Metrics["writable"]; ok {
			m["writable"] = value
		}
		if write.Status == "unavailable" && ctx.Err() == nil {
			m["unsafe_links"] = 1
		}
		return report(m)
	case "api":
		return h.APIProbeAt(ctx, h.api())
	case "database", "queues", "processing", "rag", "invariants", "llm", "sources", "plugins":
		return h.databaseProbe(ctx, name)
	case "mts_link":
		return h.mtsLinkProbe(ctx, target)
	case "llm_probe":
		return h.llmProbe(ctx, target)
	case "embedding":
		key, _ := readLocal(h.Data, "secrets/embedding-key", 4096)
		return h.SyntheticEmbedding(ctx, fmt.Sprintf("http://127.0.0.1:%d", h.Options.EmbeddingPort), "google/embeddinggemma-2", strings.TrimSpace(string(key)))
	case "parser":
		return h.parserProbe(ctx)
	case "network":
		return h.networkProbe(ctx)
	case "certificates":
		m := map[string]int64{"ca_present": present(h.Data, "certificates/client-ca.pem"), "key_present": present(h.Data, "certificates/client-ca.key"), "client_present": present(h.Data, "certificates/client.p12"), "password_present": present(h.Data, "certificates/client-password.txt")}
		b, e := readLocal(h.Data, "certificates/client-ca.pem", 64<<10)
		if e == nil {
			block, _ := pem.Decode(b)
			if block != nil {
				if cert, e := x509.ParseCertificate(block.Bytes); e == nil {
					m["ca_valid"] = boolean(cert.IsCA && time.Now().After(cert.NotBefore) && time.Now().Before(cert.NotAfter))
					if days := int64(time.Until(cert.NotAfter).Hours() / 24); days > 0 {
						m["expires_days"] = days
					}
					if key, e := readLocal(h.Data, "certificates/client-ca.key", 64<<10); e == nil {
						_, e = tls.X509KeyPair(b, key)
						m["key_matches"] = boolean(e == nil)
					}
				}
			}
		}
		if cert, e := h.clientTLS(); e == nil {
			m["client_valid"] = 1
			{
				roots := x509.NewCertPool()
				if b, e := readLocal(h.Data, "certificates/client-ca.pem", 64<<10); e == nil && roots.AppendCertsFromPEM(b) {
					_, e = cert.Leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
					m["client_trusted"] = boolean(e == nil)
				}
			}
		}
		r := report(m)
		if m["ca_valid"] == 0 || m["key_matches"] == 0 || m["client_valid"] == 0 || m["client_trusted"] == 0 {
			r.Status = "warning"
		}
		return r
	case "logs":
		return h.logProbe(ctx)
	case "ui":
		m := map[string]int64{}
		start := time.Now()
		for key, path := range map[string]string{"html": "/app/", "script": "/app/assets/app.js", "stylesheet": "/app/assets/app.css", "debugger": "/app/assets/chat-debug.js"} {
			req, _ := http.NewRequestWithContext(ctx, "GET", h.api()+path, nil)
			res, e := h.Client.Do(req)
			if e == nil {
				m[key] = boolean(res.StatusCode == 200)
				res.Body.Close()
			}
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", h.api()+"/api/v1/chat/debug/live", nil)
		res, e := h.Client.Do(req)
		if e == nil {
			m["realtime"] = boolean(res.StatusCode == 200 && strings.Contains(res.Header.Get("Content-Type"), "text/event-stream"))
			res.Body.Close()
		}
		m["elapsed_ms"] = time.Since(start).Milliseconds()
		return report(m)
	}
	return Result{Status: "unsupported"}
}
func (h *LocalHost) Repair(ctx context.Context, name string, target int) Result {
	if !elevated() {
		return Result{Status: "permission_denied"}
	}
	if name == "service_start" || name == "service_restart" {
		return repairService(ctx, h.Root, name, target)
	}
	if name == "mts_link_auth_reset" {
		if target != 0 {
			return Result{Status: "invalid_request"}
		}
		return h.mtsLinkAuthReset(ctx)
	}
	if name == "analysis_wake" {
		if target != 0 {
			return Result{Status: "invalid_request"}
		}
		return h.analysisWake(ctx)
	}
	if name == "queue_pause" || name == "queue_resume" {
		paused := name == "queue_pause"
		b, _ := json.Marshal(map[string]bool{"paused": paused})
		v, s, e := h.http(ctx, "PUT", h.api()+"/api/v1/system/processing/pause", b, "application/json")
		if e == nil && s == 200 && v["paused"] == paused {
			return report(map[string]int64{"plan_ready": 1, "permission_granted": 1, "applied": 1, "verified": 1})
		}
		return Result{Status: "failed"}
	}
	return Result{Status: "unsupported"}
}
func (h *LocalHost) networkProbe(ctx context.Context) Result {
	m := map[string]int64{}
	host := h.Options.PublicHost
	if host == "" {
		return Result{Status: "unavailable", Metrics: m}
	}
	m["configured"] = 1
	start := time.Now()
	_, e := net.DefaultResolver.LookupHost(ctx, host)
	m["dns"] = boolean(e == nil)
	conn, e := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
	m["tcp"] = boolean(e == nil)
	if e == nil {
		conn.Close()
	}
	conn, e = (&tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}}).DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
	if e == nil {
		defer conn.Close()
		m["tls"] = 1
		m["certificate_valid"] = 1
		cert := conn.(*tls.Conn).ConnectionState().PeerCertificates[0]
		if days := int64(time.Until(cert.NotAfter).Hours() / 24); days > 0 {
			m["expires_days"] = days
		}
	}

	clientTLS, certificateErr := h.clientTLS()
	if certificateErr == nil {
		transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host, Certificates: []tls.Certificate{clientTLS}}}
		client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		request, _ := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/health/live", nil)
		if response, e := client.Do(request); e == nil {
			if response.TLS != nil && len(response.TLS.VerifiedChains) > 0 {
				m["tls"] = 1
				m["certificate_valid"] = 1
			}
			var live struct {
				Status string `json:"status"`
			}
			if json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&live) == nil {
				m["mtls_live"] = boolean(response.StatusCode == 200 && live.Status == "ok")
			}
			response.Body.Close()
		}
		transport.CloseIdleConnections()
		anonymous := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host}}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if response, e := anonymous.Do(request.Clone(ctx)); e != nil {
			m["anonymous_denied"] = boolean(m["mtls_live"] == 1 && (strings.Contains(e.Error(), "certificate required") || strings.Contains(e.Error(), "bad certificate")))
		} else {
			m["anonymous_denied"] = boolean(response.StatusCode == 401 || response.StatusCode == 403)
			response.Body.Close()
		}
		anonymous.CloseIdleConnections()
	}
	m["elapsed_ms"] = time.Since(start).Milliseconds()
	r := report(m)
	if m["tls"] == 0 {
		r.Status = "failed"
	}
	return r
}
func (h *LocalHost) parserProbe(ctx context.Context) Result {
	base := fmt.Sprintf("http://127.0.0.1:%d", h.Options.ParserPort)
	return h.ParserProbeAt(ctx, base)
}
func (h *LocalHost) ParserProbeAt(ctx context.Context, base string) Result {
	start := time.Now()
	v, s, e := h.http(ctx, "GET", base+"/health", nil, "")
	m := map[string]int64{"reachable": boolean(e == nil), "ready": boolean(e == nil && s == 200 && v["status"] == "ok")}
	var doc bytes.Buffer
	z := zip.NewWriter(&doc)
	f, _ := z.Create("[Content_Types].xml")
	io.WriteString(f, `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`)
	f, _ = z.Create("word/document.xml")
	io.WriteString(f, `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Synthetic support test</w:t></w:r></w:p></w:body></w:document>`)
	z.Close()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "synthetic.docx")
	part.Write(doc.Bytes())
	form.Close()
	v, s, e = h.http(ctx, "POST", base+"/extract", body.Bytes(), form.FormDataContentType())
	if text, ok := v["text"].(string); ok {
		m["synthetic_valid"] = boolean(e == nil && s == 200 && strings.Contains(text, "Synthetic support test"))
	}
	m["elapsed_ms"] = time.Since(start).Milliseconds()
	r := report(m)
	if m["synthetic_valid"] == 0 {
		r.Status = "failed"
	}
	return r
}
func (h *LocalHost) db(ctx context.Context) (*pgx.Conn, error) {
	b, e := readLocal(h.Data, "secrets/database-password", 4096)
	if e != nil {
		return nil, ErrUnavailable
	}
	cfg, e := pgx.ParseConfig(fmt.Sprintf("postgres://improver@127.0.0.1:%d/improver?sslmode=disable", h.Options.DatabasePort))
	if e != nil {
		return nil, ErrUnavailable
	}
	cfg.Password = strings.TrimSpace(string(b))
	cfg.RuntimeParams = map[string]string{"default_transaction_read_only": "on", "statement_timeout": "5000", "lock_timeout": "1000", "application_name": "ai-secretary-support", "search_path": "public"}
	cfg.ConnectTimeout = 3 * time.Second
	cfg.Fallbacks = nil
	return pgx.ConnectConfig(ctx, cfg)
}
func (h *LocalHost) decryptSecret(value string) (string, error) {
	b, e := readLocal(h.Data, "secrets/master-key", 4096)
	if e != nil {
		return "", ErrUnavailable
	}
	key := sha256.Sum256(bytes.TrimSpace(b))
	block, e := aes.NewCipher(key[:])
	if e != nil {
		return "", ErrUnavailable
	}
	a, e := cipher.NewGCM(block)
	if e != nil {
		return "", ErrUnavailable
	}
	raw, e := base64.URLEncoding.DecodeString(value)
	if e != nil || len(raw) < a.NonceSize()+a.Overhead() {
		return "", ErrUnavailable
	}
	plain, e := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte("improver:v1"))
	if e != nil {
		return "", ErrUnavailable
	}
	return string(plain), nil
}

func (h *LocalHost) clientTLS() (tls.Certificate, error) {
	bundle, e := readLocal(h.Data, "certificates/client.p12", 1<<20)
	if e != nil {
		return tls.Certificate{}, e
	}
	password, e := readLocal(h.Data, "certificates/client-password.txt", 4096)
	if e != nil {
		return tls.Certificate{}, e
	}
	key, leaf, chain, e := pkcs12.DecodeChain(bundle, strings.TrimSpace(string(password)))
	if e != nil {
		return tls.Certificate{}, ErrUnavailable
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return tls.Certificate{}, ErrUnavailable
	}
	a, e := x509.MarshalPKIXPublicKey(signer.Public())
	if e != nil {
		return tls.Certificate{}, ErrUnavailable
	}
	b, e := x509.MarshalPKIXPublicKey(leaf.PublicKey)
	if e != nil || !bytes.Equal(a, b) || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return tls.Certificate{}, ErrUnavailable
	}
	result := tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key, Leaf: leaf}
	for _, cert := range chain {
		result.Certificate = append(result.Certificate, cert.Raw)
	}
	return result, nil
}

func (h *LocalHost) SyntheticEmbedding(ctx context.Context, base, model, key string) Result {
	start := time.Now()
	v, s, e := h.http(ctx, "GET", base+"/health", nil, "")
	m := map[string]int64{"reachable": boolean(e == nil && s == 200), "ready": boolean(e == nil && s == 200 && (v["status"] == "ok" || v["status"] == "ready"))}
	body, _ := json.Marshal(map[string]string{"model": model, "input": "Synthetic support test"})
	req, _ := http.NewRequestWithContext(ctx, "POST", base+"/v1/embeddings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if response, e := h.Client.Do(req); e == nil {
		defer response.Body.Close()
		var result struct {
			Data []struct {
				Embedding []float64 `json:"embedding"`
			} `json:"data"`
		}
		if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result) == nil && response.StatusCode == 200 && len(result.Data) == 1 && len(result.Data[0].Embedding) > 0 && len(result.Data[0].Embedding) < 65536 {
			m["synthetic_valid"] = 1
			m["dimensions"] = int64(len(result.Data[0].Embedding))
		}
	}
	m["elapsed_ms"] = time.Since(start).Milliseconds()
	r := report(m)
	if m["synthetic_valid"] == 0 {
		r.Status = "failed"
	}
	return r
}

func (h *LocalHost) APIProbeAt(ctx context.Context, base string) Result {
	start := time.Now()
	m := map[string]int64{}
	v, status, e := h.http(ctx, "GET", base+"/health/live", nil, "")
	m["live"] = boolean(e == nil && status == 200 && v["status"] == "ok")
	if s, ok := v["version"].(string); ok {
		version(m, s)
	}
	v, status, e = h.http(ctx, "GET", base+"/health/ready", nil, "")
	m["ready"] = boolean(e == nil && status == 200 && v["status"] == "ready")
	m["schema_revision"] = number(v, "database_schema_version")
	m["elapsed_ms"] = time.Since(start).Milliseconds()
	r := report(m)
	if m["live"] == 0 || m["ready"] == 0 {
		r.Status = "failed"
	}
	return r
}
