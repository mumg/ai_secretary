package gatewaylink

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func (identity DesktopIdentity) Validate() error {
	u, err := url.Parse(identity.Gateway)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || !validID(identity.Installation) || !validID(identity.ID) || identity.Version != 1 {
		return errors.New("invalid desktop connection file")
	}
	outer, err := tls.X509KeyPair([]byte(identity.OuterCert), []byte(identity.OuterKey))
	if err != nil {
		return errors.New("invalid gateway client identity")
	}
	cert, err := x509.ParseCertificate(outer.Certificate[0])
	if err != nil {
		return err
	}
	id, role, err := identityFromCertificate(cert)
	if err != nil || role != "client" || id != identity.Installation || !hasClientUsage(cert) || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
		return errors.New("gateway identity does not match installation")
	}
	inner, err := tls.X509KeyPair([]byte(identity.InnerCert), []byte(identity.InnerKey))
	if err != nil {
		return errors.New("invalid inner client identity")
	}
	client, err := x509.ParseCertificate(inner.Certificate[0])
	if err != nil || !hasClientUsage(client) || time.Now().Before(client.NotBefore) || time.Now().After(client.NotAfter) {
		return errors.New("invalid inner client certificate")
	}
	if pin, err := hex.DecodeString(identity.InnerServerPin); err != nil || len(pin) != 32 {
		return errors.New("invalid inner server pin")
	}
	return nil
}

func identityFromCertificate(cert *x509.Certificate) (string, string, error) { return identity(cert) }

type desktopConn struct {
	net.Conn
	ws     *websocket.Conn
	cancel context.CancelFunc
}

func (c *desktopConn) Close() error {
	err := c.Conn.Close()
	c.ws.CloseNow()
	c.cancel()
	return err
}

// DesktopTransport tunnels each HTTP connection through external and inner
// mTLS. The gateway sees only encrypted inner TLS bytes.
func DesktopTransport(identity DesktopIdentity) (*http.Transport, error) {
	return desktopTransportWithRoot(identity, "")
}

func desktopTransportWithRoot(identity DesktopIdentity, rootFile string) (*http.Transport, error) {
	if err := identity.Validate(); err != nil {
		return nil, err
	}
	outer, _ := tls.X509KeyPair([]byte(identity.OuterCert), []byte(identity.OuterKey))
	inner, _ := tls.X509KeyPair([]byte(identity.InnerCert), []byte(identity.InnerKey))
	ext, err := trustedHTTP(rootFile, &outer)
	if err != nil {
		return nil, err
	}
	ext.Timeout = 0
	u := strings.TrimRight(identity.Gateway, "/")
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		streamCtx, cancel := context.WithCancel(ctx)
		ws, response, err := websocket.Dial(streamCtx, "wss"+strings.TrimPrefix(u, "https")+"/api/v1/tunnels/client", &websocket.DialOptions{
			HTTPClient: ext, Subprotocols: []string{"ai-secretary-tunnel.v1"},
		})
		if err != nil {
			cancel()
			if response != nil {
				return nil, errors.New("gateway rejected connection: " + response.Status)
			}
			return nil, err
		}
		if ws.Subprotocol() != "ai-secretary-tunnel.v1" {
			ws.CloseNow()
			cancel()
			return nil, errors.New("unexpected gateway protocol")
		}
		ws.SetReadLimit(1 << 20)
		raw := websocket.NetConn(streamCtx, ws, websocket.MessageBinary)
		conn := tls.Client(raw, &tls.Config{MinVersion: tls.VersionTLS13,
			ServerName: "secretary.internal", InsecureSkipVerify: true, // Verified by the exact certificate pin below.
			Certificates: []tls.Certificate{inner}, VerifyConnection: func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) != 1 {
					return errors.New("unexpected inner server chain")
				}
				cert := state.PeerCertificates[0]
				pin := sha256.Sum256(cert.Raw)
				if hex.EncodeToString(pin[:]) != identity.InnerServerPin || time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) || cert.VerifyHostname("secretary.internal") != nil {
					return errors.New("inner server identity mismatch")
				}
				return nil
			},
		})
		if err := conn.HandshakeContext(ctx); err != nil {
			conn.Close()
			ws.CloseNow()
			cancel()
			return nil, err
		}
		return &desktopConn{Conn: conn, ws: ws, cancel: cancel}, nil
	}
	return &http.Transport{DialTLSContext: dial, ForceAttemptHTTP2: false,
		MaxIdleConns: 16, IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 30 * time.Second}, nil
}
