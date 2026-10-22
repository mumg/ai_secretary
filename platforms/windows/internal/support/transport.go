package support

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Transport struct {
	base, token, peer, id string
	client                *http.Client
}

func NewTransport(base string, c Credentials, owner bool, client *http.Client) (*Transport, error) {
	u, e := url.Parse(base)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "/support/v1" {
		return nil, ErrProtocol
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	copyClient := *client
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	copyClient.Timeout = 15 * time.Second
	token := c.Doctor
	if owner {
		token = c.Owner
	}
	if !hexSize(token, 32) || !hexSize(c.ID, 16) {
		return nil, ErrProtocol
	}
	peer := make([]byte, 16)
	if _, e = rand.Read(peer); e != nil {
		return nil, e
	}
	return &Transport{strings.TrimRight(base, "/"), token, hex.EncodeToString(peer), c.ID, &copyClient}, nil
}
func (t *Transport) request(ctx context.Context, method, path string, body []byte, ack uint64) ([]byte, int, error) {
	req, e := http.NewRequestWithContext(ctx, method, t.base+path, bytes.NewReader(body))
	if e != nil {
		return nil, 0, ErrProtocol
	}
	req.Header.Set("Authorization", "Bearer "+t.token)
	req.Header.Set("X-Support-Peer", t.peer)
	req.Header.Set("X-Support-Ack", fmt.Sprint(ack))
	req.Header.Set("Content-Type", "application/json")
	res, e := t.client.Do(req)
	if e != nil {
		return nil, 0, ErrUnavailable
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, MaxPacket+1))
	if e != nil || len(b) > MaxPacket {
		return nil, res.StatusCode, ErrProtocol
	}
	return b, res.StatusCode, nil
}
func (t *Transport) Register(ctx context.Context, c Credentials) error {
	b, _ := json.Marshal(Registration{c.ID, tokenHash(c.Owner), tokenHash(c.Doctor), Protocol})
	_, status, e := t.request(ctx, "POST", "/sessions", b, 0)
	if e != nil || status != 201 {
		return ErrUnavailable
	}
	return nil
}
func (t *Transport) Close(ctx context.Context) { t.request(ctx, "DELETE", "/sessions/"+t.id, nil, 0) }
func (t *Transport) Send(ctx context.Context, p Packet) error {
	b, _ := json.Marshal(p)
	for n := 0; n < 3; n++ {
		_, status, e := t.request(ctx, "POST", "/sessions/"+t.id+"/send", b, 0)
		if e == nil && status == 204 {
			return nil
		}
		if status != 0 && status != 503 {
			return ErrUnavailable
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(n+1) * time.Second):
		}
	}
	return ErrUnavailable
}
func (t *Transport) Receive(ctx context.Context, ack uint64) (Packet, error) {
	failures := 0
	for {
		b, status, e := t.request(ctx, "GET", "/sessions/"+t.id+"/receive", nil, ack)
		if e != nil {
			failures++
			if failures >= 3 {
				return Packet{}, e
			}
			select {
			case <-ctx.Done():
				return Packet{}, ctx.Err()
			case <-time.After(time.Second):
			}
			continue
		}
		failures = 0
		if status == 204 {
			continue
		}
		if status != 200 {
			return Packet{}, ErrUnavailable
		}
		var p Packet
		if strict(b, &p) != nil {
			return Packet{}, ErrProtocol
		}
		return p, nil
	}
}
