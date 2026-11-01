package gatewaylink

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestProxySettingsRejectCredentialsInURL(t *testing.T) {
	for _, settings := range []ProxySettings{
		{URL: "http://user:secret@proxy.test:8080"},
		{URL: "socks5://proxy.test:1080"},
		{URL: "http://proxy.test/path"},
		{Username: "user"},
		{URL: "http://proxy.test:8080", Password: "secret"},
		{URL: "http://proxy.test:8080", AuthMode: "kerberos", Username: "user", Password: "secret"},
		{URL: "http://proxy.test:8080", AuthMode: "ntlm", Username: "user"},
		{URL: "http://proxy.test:8080", AuthMode: "none", Username: "user"},
	} {
		if settings.Validate() == nil {
			t.Fatalf("accepted invalid proxy settings: %#v", settings)
		}
	}
}

func TestGatewayProxyFallbackAndBasicAuthentication(t *testing.T) {
	gateway := newTestGateway(t, false)
	root := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(root, gateway.caPEM, 0600); err != nil {
		t.Fatal(err)
	}
	for _, auth := range []bool{false, true} {
		name := "without_auth"
		if auth {
			name = "basic_auth"
		}
		t.Run(name, func(t *testing.T) {
			var proxyCalls atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				proxyCalls.Add(1)
				expected := ""
				if auth {
					expected = "Basic dXNlcjpzZWNyZXQ="
				}
				if r.Method != http.MethodConnect || r.Header.Get("Proxy-Authorization") != expected {
					w.WriteHeader(http.StatusProxyAuthRequired)
					return
				}
				upstream, err := net.Dial("tcp", r.Host)
				if err != nil {
					w.WriteHeader(http.StatusBadGateway)
					return
				}
				client, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					upstream.Close()
					return
				}
				_, _ = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
				go func() { _, _ = io.Copy(upstream, client); upstream.Close() }()
				_, _ = io.Copy(client, upstream)
				client.Close()
			}))
			defer proxy.Close()
			settings := ProxySettings{URL: proxy.URL}
			if auth {
				settings.Username, settings.Password = "user", "secret"
			}
			client, err := trustedHTTPWithProxy(root, nil, settings)
			if err != nil {
				t.Fatal(err)
			}
			// A network where the gateway cannot be reached directly but its proxy can.
			client.Transport.(*routeTransport).direct.DialContext = func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("direct connection unavailable")
			}
			resp, err := client.Get(gateway.server.URL + "/api/v1/devices")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized || proxyCalls.Load() != 1 {
				t.Fatalf("proxy was not used with TLS verification: status=%d calls=%d", resp.StatusCode, proxyCalls.Load())
			}
			client.CloseIdleConnections()
			if auth {
				// The same proxy route must carry the long-lived mobile tunnel.
				dir := testEnrollment(t, gateway)
				outerCert, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"))
				if err != nil {
					t.Fatal(err)
				}
				outer, err := trustedHTTPWithProxy(root, &outerCert, settings)
				if err != nil {
					t.Fatal(err)
				}
				outer.Timeout = 0
				outer.Transport.(*routeTransport).direct.DialContext = func(context.Context, string, string) (net.Conn, error) {
					return nil, errors.New("direct connection unavailable")
				}
				innerCert, err := tls.LoadX509KeyPair(filepath.Join(dir, "inner-server.crt"), filepath.Join(dir, "inner-server.key"))
				if err != nil {
					t.Fatal(err)
				}
				roots := x509.NewCertPool()
				pem, err := os.ReadFile(filepath.Join(dir, "inner-client.crt"))
				if err != nil || !roots.AppendCertsFromPEM(pem) {
					t.Fatal("invalid inner client certificate", err)
				}
				inner := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{innerCert}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots}
				cfg, err := Load(dir)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				connected := make(chan bool, 1)
				done := make(chan error, 1)
				go func() {
					done <- session(ctx, cfg, outer, inner, http.NotFoundHandler(), func(ok bool) { connected <- ok })
				}()
				select {
				case ok := <-connected:
					if !ok {
						t.Fatal("tunnel did not connect")
					}
				case <-ctx.Done():
					t.Fatal("tunnel did not connect through proxy")
				}
				cancel()
				<-done
				if proxyCalls.Load() < 2 {
					t.Fatal("tunnel bypassed proxy")
				}
			}
		})
	}
}

func TestProxyRouteSwitchesBackAfterProxyFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	var directCalls, proxyCalls atomic.Int32
	var directOnline, proxyOnline atomic.Bool
	proxyOnline.Store(true)
	dial := (&net.Dialer{}).DialContext
	transport := &routeTransport{direct: &http.Transport{DisableKeepAlives: true}, proxy: &http.Transport{DisableKeepAlives: true}}
	transport.direct.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		directCalls.Add(1)
		if !directOnline.Load() {
			return nil, errors.New("direct offline")
		}
		return dial(ctx, network, address)
	}
	transport.proxy.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		proxyCalls.Add(1)
		if !proxyOnline.Load() {
			return nil, errors.New("proxy offline")
		}
		return dial(ctx, network, address)
	}
	client := &http.Client{Transport: transport}
	for _, expected := range []struct{ direct, proxy int32 }{{1, 1}, {2, 2}} {
		resp, err := client.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if directCalls.Load() != expected.direct || proxyCalls.Load() != expected.proxy {
			t.Fatalf("unexpected route attempts: direct=%d proxy=%d", directCalls.Load(), proxyCalls.Load())
		}
		proxyOnline.Store(false)
		directOnline.Store(true)
	}
}

func TestGatewayProxyNTLMConnect(t *testing.T) {
	gateway := newTestGateway(t, false)
	root := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(root, gateway.caPEM, 0600); err != nil {
		t.Fatal(err)
	}
	challenge := make([]byte, 48)
	copy(challenge, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(challenge[8:], 2)
	binary.LittleEndian.PutUint32(challenge[20:], 0x00088201)
	copy(challenge[24:], []byte{1, 2, 3, 4, 5, 6, 7, 8})
	var calls atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || calls.Add(1) != 1 {
			t.Error("unexpected initial CONNECT")
			w.WriteHeader(400)
			return
		}
		if encoded := r.Header.Get("Proxy-Authorization"); len(encoded) < 6 || encoded[:5] != "NTLM " {
			t.Error("missing NTLM negotiate token")
			w.WriteHeader(407)
			return
		}
		// Go's HTTP server closes a rejected CONNECT. A real NTLM proxy must
		// keep this socket for type 1/2/3, so own the fixture socket explicitly.
		client, buffered, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer client.Close()
		_, err = client.Write([]byte("HTTP/1.1 407 Proxy Authentication Required\r\nContent-Length: 0\r\nConnection: keep-alive\r\nProxy-Authenticate: NTLM " + base64.StdEncoding.EncodeToString(challenge) + "\r\n\r\n"))
		if err != nil {
			t.Error(err)
			return
		}
		authenticated, err := http.ReadRequest(buffered.Reader)
		if err != nil {
			t.Error(err)
			return
		}
		defer authenticated.Body.Close()
		encoded := authenticated.Header.Get("Proxy-Authorization")
		if calls.Add(1) != 2 || authenticated.Method != http.MethodConnect || authenticated.Host != r.Host || len(encoded) < 6 || encoded[:5] != "NTLM " {
			t.Error("invalid authenticated CONNECT")
			return
		}
		token, err := base64.StdEncoding.DecodeString(encoded[5:])
		if err != nil || len(token) < 12 || binary.LittleEndian.Uint32(token[8:]) != 3 {
			t.Error("missing NTLM authenticate message")
			return
		}
		upstream, err := net.Dial("tcp", r.Host)
		if err != nil {
			t.Error(err)
			return
		}
		defer upstream.Close()
		if _, err = client.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
			t.Error(err)
			return
		}
		go func() { _, _ = io.Copy(upstream, buffered); upstream.Close() }()
		_, _ = io.Copy(client, upstream)
	}))
	defer proxy.Close()
	client, err := trustedHTTPWithProxy(root, nil, ProxySettings{URL: proxy.URL, AuthMode: "ntlm", Username: "DOMAIN\\employee", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	client.Transport.(*routeTransport).direct.DialContext = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("direct unavailable") }
	resp, err := client.Get(gateway.server.URL + "/api/v1/devices")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || calls.Load() != 2 {
		t.Fatalf("NTLM tunnel failed: status=%d CONNECTs=%d", resp.StatusCode, calls.Load())
	}
}
