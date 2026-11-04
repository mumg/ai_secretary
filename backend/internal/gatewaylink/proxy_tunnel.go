package gatewaylink

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"time"
)

// ProxyTunnelDialer supplies CONNECT tunnels without changing the caller's TLS
// verification. An explicitly configured proxy is the only permitted route.
func ProxyTunnelDialer(settings ProxySettings) (func(context.Context, string, string) (net.Conn, error), error) {
	u, err := proxyURL(settings)
	if err != nil {
		return nil, err
	}
	direct := (&net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	if u == nil {
		return direct, nil
	}
	if settings.AuthMode == "ntlm" {
		return ntlmProxyDialer(u, settings), nil
	}
	return func(ctx context.Context, network, target string) (net.Conn, error) {
		address := u.Host
		if u.Port() == "" {
			port := "80"
			if u.Scheme == "https" {
				port = "443"
			}
			address = net.JoinHostPort(u.Hostname(), port)
		}
		conn, e := direct(ctx, network, address)
		if e != nil {
			return nil, fmt.Errorf("proxy connection failed")
		}
		ok := false
		defer func() {
			if !ok {
				conn.Close()
			}
		}()
		if u.Scheme == "https" {
			secure := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()})
			if secure.HandshakeContext(ctx) != nil {
				return nil, fmt.Errorf("proxy TLS handshake failed")
			}
			conn = secure
		}
		deadline := time.Now().Add(20 * time.Second)
		if at, exists := ctx.Deadline(); exists && at.Before(deadline) {
			deadline = at
		}
		_ = conn.SetDeadline(deadline)
		authorization := ""
		if u.User != nil {
			password, _ := u.User.Password()
			authorization = "Basic " + base64.StdEncoding.EncodeToString([]byte(u.User.Username()+":"+password))
		}
		if strings.ContainsAny(target, "\r\n") {
			return nil, fmt.Errorf("invalid tunnel address")
		}
		reader := bufio.NewReader(conn)
		response, e := proxyConnect(conn, reader, target, authorization)
		if e != nil {
			return nil, fmt.Errorf("proxy CONNECT failed")
		}
		if response.StatusCode != 200 {
			response.Body.Close()
			return nil, fmt.Errorf("proxy CONNECT rejected")
		}
		_ = conn.SetDeadline(time.Time{})
		ok = true
		return &proxyBufferedConn{Conn: conn, reader: reader}, nil
	}, nil
}
