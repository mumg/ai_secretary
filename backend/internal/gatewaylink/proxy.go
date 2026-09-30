package gatewaylink

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Azure/go-ntlmssp"
)

// ProxySettings applies only to outbound connections to the gateway. Credentials
// are never embedded in the gateway URL or in the mobile pairing QR code.
type ProxySettings struct {
	URL      string `json:"url,omitempty"`
	AuthMode string `json:"auth_mode,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

func (p ProxySettings) Validate() error {
	if p.URL == "" {
		if p.Username != "" || p.Password != "" || p.AuthMode != "" {
			return errors.New("proxy credentials require a proxy address")
		}
		return nil
	}
	u, err := url.Parse(p.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || len(p.URL) > 2048 || len(p.Username) > 256 || len(p.Password) > 1024 || (p.Password != "" && p.Username == "") || (p.AuthMode != "" && p.AuthMode != "none" && p.AuthMode != "basic" && p.AuthMode != "ntlm") || (p.AuthMode == "none" && (p.Username != "" || p.Password != "")) || (p.AuthMode == "ntlm" && (p.Username == "" || p.Password == "")) {
		return errors.New("invalid HTTP(S) proxy settings")
	}
	return nil
}

func proxyURL(p ProxySettings) (*url.URL, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if p.URL == "" {
		return nil, nil
	}
	u, _ := url.Parse(p.URL)
	if p.Username != "" && p.AuthMode != "ntlm" && p.AuthMode != "none" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u, nil
}

// routeTransport tries a direct connection first and falls back to the
// configured proxy only on transport errors. A successful proxy route is cached
// briefly; a failed cached route immediately retries direct. This lets a laptop
// move between networks without restarting the application.
type routeTransport struct {
	direct        *http.Transport
	proxy         *http.Transport
	mu            sync.Mutex
	viaProxyUntil time.Time
}

func (t *routeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	proxyFirst := time.Now().Before(t.viaProxyUntil)
	t.mu.Unlock()
	first, second := http.RoundTripper(t.direct), http.RoundTripper(t.proxy)
	if proxyFirst {
		first, second = second, first
	}
	resp, err := first.RoundTrip(req)
	if err == nil || req.Context().Err() != nil || (req.Body != nil && req.GetBody == nil) {
		return resp, err
	}
	retry := req.Clone(req.Context())
	if req.Body != nil {
		retry.Body, err = req.GetBody()
		if err != nil {
			return nil, err
		}
	}
	resp, retryErr := second.RoundTrip(retry)
	if retryErr == nil {
		t.mu.Lock()
		if proxyFirst {
			t.viaProxyUntil = time.Time{}
		} else {
			t.viaProxyUntil = time.Now().Add(30 * time.Second)
		}
		t.mu.Unlock()
		return resp, nil
	}
	// Transport errors can include the proxy URL (and its credentials).
	return nil, errors.New("gateway unavailable directly and through proxy")
}

func (t *routeTransport) CloseIdleConnections() {
	t.direct.CloseIdleConnections()
	t.proxy.CloseIdleConnections()
}

func newRouteTransport(base *http.Transport, settings ProxySettings) (http.RoundTripper, error) {
	u, err := proxyURL(settings)
	if err != nil || u == nil {
		return base, err
	}
	direct := base.Clone()
	direct.DialContext = (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	viaProxy := base.Clone()
	if settings.AuthMode == "ntlm" {
		// NTLM binds its challenge/response to one CONNECT socket. net/http's
		// built-in proxy support sends only Basic, so establish the tunnel here.
		viaProxy.Proxy = nil
		viaProxy.DialContext = ntlmProxyDialer(u, settings)
	} else {
		viaProxy.Proxy = http.ProxyURL(u)
		viaProxy.DialContext = (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	}
	// net/http derives Proxy-Authorization for CONNECT from URL.User. Keep the
	// password out of error strings by wrapping failures above.
	return &routeTransport{direct: direct, proxy: viaProxy}, nil
}

func ntlmProxyDialer(proxy *url.URL, settings ProxySettings) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		proxyAddress := proxy.Host
		if proxy.Port() == "" {
			if proxy.Scheme == "https" {
				proxyAddress = net.JoinHostPort(proxy.Hostname(), "443")
			} else {
				proxyAddress = net.JoinHostPort(proxy.Hostname(), "80")
			}
		}
		conn, err := (&net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, network, proxyAddress)
		if err != nil {
			return nil, errors.New("proxy connection failed")
		}
		defer func() {
			if err != nil {
				conn.Close()
			}
		}()
		if proxy.Scheme == "https" {
			secure := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: proxy.Hostname()})
			if err = secure.HandshakeContext(ctx); err != nil {
				return nil, errors.New("proxy TLS handshake failed")
			}
			conn = secure
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		} else {
			_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
		}
		reader := bufio.NewReader(conn)
		negotiate, e := ntlmssp.NewNegotiateMessage("", "")
		if e != nil {
			err = e
			return nil, errors.New("proxy NTLM negotiation failed")
		}
		response, e := proxyConnect(conn, reader, target, "NTLM "+base64.StdEncoding.EncodeToString(negotiate))
		if e != nil {
			err = e
			return nil, errors.New("proxy CONNECT failed")
		}
		if response.StatusCode != http.StatusProxyAuthRequired {
			response.Body.Close()
			err = errors.New("proxy did not request NTLM")
			return nil, err
		}
		challenge := ntlmChallenge(response.Header.Values("Proxy-Authenticate"))
		if response.ContentLength < 0 || response.ContentLength > 1<<20 {
			response.Body.Close()
			err = errors.New("proxy NTLM challenge has unsupported body framing")
			return nil, err
		}
		if _, e = io.Copy(io.Discard, response.Body); e != nil {
			response.Body.Close()
			err = errors.New("proxy NTLM challenge body failed")
			return nil, err
		}
		response.Body.Close()
		if challenge == "" {
			err = errors.New("proxy NTLM challenge missing")
			return nil, err
		}
		decoded, e := base64.StdEncoding.DecodeString(challenge)
		if e != nil {
			err = e
			return nil, errors.New("invalid proxy NTLM challenge")
		}
		_, _, domainNeeded := ntlmssp.GetDomain(settings.Username)
		answer, e := ntlmssp.ProcessChallenge(decoded, settings.Username, settings.Password, domainNeeded)
		if e != nil {
			err = e
			return nil, errors.New("proxy NTLM authentication failed")
		}
		response, e = proxyConnect(conn, reader, target, "NTLM "+base64.StdEncoding.EncodeToString(answer))
		if e != nil {
			err = e
			return nil, errors.New("proxy CONNECT failed")
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			err = errors.New("proxy NTLM authentication rejected")
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		return &proxyBufferedConn{Conn: conn, reader: reader}, nil
	}
}

type proxyBufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *proxyBufferedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }

func ntlmChallenge(headers []string) string {
	for _, header := range headers {
		for _, part := range strings.Split(header, ",") {
			fields := strings.Fields(strings.TrimSpace(part))
			if len(fields) == 2 && strings.EqualFold(fields[0], "NTLM") {
				return fields[1]
			}
		}
	}
	return ""
}

func proxyConnect(conn net.Conn, reader *bufio.Reader, target, authorization string) (*http.Response, error) {
	if _, err := fmt.Fprintf(conn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nProxy-Connection: Keep-Alive\r\nProxy-Authorization: %s\r\n\r\n", target, target, authorization); err != nil {
		return nil, err
	}
	return http.ReadResponse(reader, &http.Request{Method: http.MethodConnect})
}
