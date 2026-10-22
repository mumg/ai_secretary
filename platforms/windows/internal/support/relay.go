package support

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Registration struct {
	ID         string `json:"id"`
	OwnerHash  string `json:"owner_hash"`
	DoctorHash string `json:"doctor_hash"`
	Protocol   int    `json:"protocol"`
}
type mailbox struct {
	packets   []Packet
	sent, ack uint64
	last      Packet
	wake      chan struct{}
}
type relaySession struct {
	registration  Registration
	expires       time.Time
	peer          string
	owner, doctor mailbox
	requests      int
}
type Relay struct {
	mu            sync.Mutex
	sessions      map[string]*relaySession
	registrations map[string]time.Time
	TTL           time.Duration
	Now           func() time.Time
}

func NewRelay() *Relay {
	return &Relay{sessions: map[string]*relaySession{}, registrations: map[string]time.Time{}, TTL: 30 * time.Minute, Now: time.Now}
}
func newMailbox() mailbox { return mailbox{wake: make(chan struct{}, 1)} }
func reject(w http.ResponseWriter, status int) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "support request rejected", status)
}
func (r *Relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !strings.HasPrefix(req.URL.Path, "/support/v1/") {
		reject(w, 404)
		return
	}
	path := strings.TrimPrefix(req.URL.Path, "/support/v1")
	if req.URL.RawQuery != "" {
		reject(w, 400)
		return
	}
	if path == "/health" && req.Method == "GET" {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok","protocol":1}`)
		return
	}
	var requestBody []byte
	if req.Method == "POST" {
		limit := int64(MaxPacket)
		if path == "/sessions" {
			limit = 1024
		}
		var e error
		requestBody, e = io.ReadAll(http.MaxBytesReader(w, req.Body, limit))
		if e != nil {
			reject(w, 400)
			return
		}
	}
	r.mu.Lock()
	now := r.Now()
	for id, s := range r.sessions {
		if !now.Before(s.expires) {
			delete(r.sessions, id)
		}
	}
	for ip, expiry := range r.registrations {
		if !now.Before(expiry) {
			delete(r.registrations, ip)
		}
	}
	if path == "/sessions" && req.Method == "POST" {
		defer r.mu.Unlock()
		var reg Registration
		if strict(requestBody, &reg) != nil || !hexSize(reg.ID, 16) || !hexSize(reg.OwnerHash, 32) || !hexSize(reg.DoctorHash, 32) || reg.OwnerHash == reg.DoctorHash || reg.Protocol != Protocol {
			reject(w, 400)
			return
		}
		ip, _, _ := net.SplitHostPort(req.RemoteAddr)
		if len(r.sessions) >= 128 || len(r.registrations) >= 1024 || now.Before(r.registrations[ip]) {
			reject(w, 429)
			return
		}
		if _, ok := r.sessions[reg.ID]; ok {
			reject(w, 409)
			return
		}
		ttl := r.TTL
		if ttl <= 0 || ttl > 30*time.Minute {
			ttl = 30 * time.Minute
		}
		r.sessions[reg.ID] = &relaySession{registration: reg, expires: now.Add(ttl), owner: newMailbox(), doctor: newMailbox()}
		r.registrations[ip] = now.Add(10 * time.Second)
		w.WriteHeader(201)
		return
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || parts[0] != "sessions" {
		r.mu.Unlock()
		reject(w, 404)
		return
	}
	s := r.sessions[parts[1]]
	if s == nil {
		r.mu.Unlock()
		reject(w, 404)
		return
	}
	token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	h := tokenHash(token)
	owner := subtle.ConstantTimeCompare([]byte(h), []byte(s.registration.OwnerHash)) == 1
	doctor := subtle.ConstantTimeCompare([]byte(h), []byte(s.registration.DoctorHash)) == 1
	if !hexSize(token, 32) || (!owner && !doctor) {
		r.mu.Unlock()
		reject(w, 401)
		return
	}
	if doctor {
		peer := req.Header.Get("X-Support-Peer")
		if !hexSize(peer, 16) || (s.peer != "" && s.peer != peer) {
			r.mu.Unlock()
			reject(w, 409)
			return
		}
		s.peer = peer
	}
	s.requests++
	if s.requests > 40000 {
		delete(r.sessions, parts[1])
		r.mu.Unlock()
		reject(w, 429)
		return
	}
	if len(parts) == 2 && req.Method == "DELETE" {
		delete(r.sessions, parts[1])
		r.mu.Unlock()
		w.WriteHeader(204)
		return
	}
	if len(parts) != 3 {
		r.mu.Unlock()
		reject(w, 404)
		return
	}
	incoming, outgoing := &s.owner, &s.doctor
	if doctor {
		incoming, outgoing = &s.doctor, &s.owner
	}
	if parts[2] == "send" && req.Method == "POST" {
		defer r.mu.Unlock()
		var p Packet
		if strict(requestBody, &p) != nil || p.Sequence < 1 || p.Sequence > 10000 || len(p.Ciphertext) < 28 || len(p.Ciphertext) > MaxPacket/2+28 {
			reject(w, 400)
			return
		}
		if p.Sequence == outgoing.sent && string(p.Ciphertext) == string(outgoing.last.Ciphertext) {
			w.WriteHeader(204)
			return
		}
		if p.Sequence != outgoing.sent+1 || len(outgoing.packets) >= 8 {
			reject(w, 409)
			return
		}
		outgoing.packets = append(outgoing.packets, p)
		outgoing.sent = p.Sequence
		outgoing.last = p
		select {
		case outgoing.wake <- struct{}{}:
		default:
		}
		w.WriteHeader(204)
		return
	}
	if parts[2] == "receive" && req.Method == "GET" {
		ack, e := strconv.ParseUint(req.Header.Get("X-Support-Ack"), 10, 64)
		if e != nil || ack < incoming.ack || ack > incoming.sent {
			r.mu.Unlock()
			reject(w, 409)
			return
		}
		incoming.ack = ack
		for len(incoming.packets) > 0 && incoming.packets[0].Sequence <= ack {
			incoming.packets = incoming.packets[1:]
		}
		wake := incoming.wake
		r.mu.Unlock()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			r.mu.Lock()
			if r.sessions[parts[1]] != s || !r.Now().Before(s.expires) {
				r.mu.Unlock()
				reject(w, 404)
				return
			}
			if len(incoming.packets) > 0 {
				p := incoming.packets[0]
				r.mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(p)
				return
			}
			r.mu.Unlock()
			select {
			case <-req.Context().Done():
				return
			case <-timer.C:
				w.WriteHeader(204)
				return
			case <-wake:
			}
		}
	}
	r.mu.Unlock()
	reject(w, 405)
}
