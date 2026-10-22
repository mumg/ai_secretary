package support

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"time"
)

const DefaultOperatorSocket = "/run/ai-secretary-gateway/support.sock"

// NewOperatorTransport is local only. Run the CLI on the gateway through SSH;
// the public HTTPS listener never accepts the doctor's bearer token.
func NewOperatorTransport(socket string, c Credentials) (*Transport, error) {
	if !filepath.IsAbs(socket) || !hexSize(c.ID, 16) || !hexSize(c.Doctor, 32) {
		return nil, ErrProtocol
	}
	client := &http.Client{Transport: &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socket)
		},
		MaxConnsPerHost: 2, MaxIdleConnsPerHost: 2,
		ResponseHeaderTimeout: 10 * time.Second,
	}}
	// Construct credential validation/peer binding through the same implementation
	// as the device transport, then replace only its local transport base.
	t, err := NewTransport(DefaultRelay, c, false, client)
	if err != nil {
		return nil, err
	}
	t.base = "http://support.local/support/v1"
	return t, nil
}
