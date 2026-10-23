// Package support implements a content-blind remote support protocol. Never put
// application content, error strings, paths or credentials in a Result.
// LogEntry is a separate, locally projected schema with sanitized URLs.
package support

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
)

const Protocol = 1
const MaxPacket = 64 << 10
const DefaultRelay = "https://ai-secretary.co/support/v1"

var ErrProtocol = errors.New("support protocol rejected")
var ErrUnavailable = errors.New("support unavailable")

type Credentials struct{ ID, Key, Doctor, Owner string }

func random(n int) []byte {
	p := make([]byte, n)
	if _, e := rand.Read(p); e != nil {
		panic(e)
	}
	return p
}
func NewCredentials() Credentials {
	return Credentials{ID: hex.EncodeToString(random(16)), Key: base64.RawURLEncoding.EncodeToString(random(32)), Doctor: hex.EncodeToString(random(32)), Owner: hex.EncodeToString(random(32))}
}
func (c Credentials) Code() string { return "AS1." + c.ID + "." + c.Key + "." + c.Doctor }
func ParseCode(code string) (Credentials, error) {
	p := strings.Split(strings.TrimSpace(code), ".")
	if len(p) != 4 || p[0] != "AS1" {
		return Credentials{}, ErrProtocol
	}
	c := Credentials{ID: p[1], Key: p[2], Doctor: p[3]}
	k, e := base64.RawURLEncoding.DecodeString(c.Key)
	if e != nil || len(k) != 32 || !hexSize(c.ID, 16) || !hexSize(c.Doctor, 32) {
		return Credentials{}, ErrProtocol
	}
	return c, nil
}
func hexSize(s string, n int) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == n && s == strings.ToLower(s)
}
func tokenHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func strict(data []byte, out any) error {
	if len(data) > MaxPacket {
		return ErrProtocol
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil {
		return ErrProtocol
	}
	if d.Decode(new(any)) != io.EOF {
		return ErrProtocol
	}
	return nil
}

type Packet struct {
	Sequence   uint64 `json:"sequence"`
	Ciphertext []byte `json:"ciphertext"`
}
type Cipher struct {
	mu            sync.Mutex
	aead          cipher.AEAD
	id, direction string
	sequence      uint64
}

func NewCipher(c Credentials, direction string) (*Cipher, error) {
	if direction != "commands" && direction != "results" {
		return nil, ErrProtocol
	}
	key, e := base64.RawURLEncoding.DecodeString(c.Key)
	if e != nil || len(key) != 32 {
		return nil, ErrProtocol
	}
	h := hmac.New(sha256.New, key)
	h.Write([]byte("AISecretarySupport/v1/" + c.ID + "/" + direction))
	block, e := aes.NewCipher(h.Sum(nil))
	if e != nil {
		return nil, e
	}
	a, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, e
	}
	return &Cipher{aead: a, id: c.ID, direction: direction}, nil
}
func (c *Cipher) aad(n uint64) []byte {
	b := []byte("AISecretarySupport/v1/" + c.id + "/" + c.direction + "/")
	return binary.BigEndian.AppendUint64(b, n)
}
func (c *Cipher) Seal(data []byte) (Packet, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(data) > MaxPacket/2 || c.sequence >= 10000 {
		return Packet{}, ErrProtocol
	}
	c.sequence++
	return Packet{c.sequence, c.aead.Seal(nil, nil, data, c.aad(c.sequence))}, nil
}
func (c *Cipher) Open(p Packet) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if p.Sequence != c.sequence+1 || p.Sequence > 10000 || len(p.Ciphertext) > MaxPacket {
		return nil, ErrProtocol
	}
	data, e := c.aead.Open(nil, nil, p.Ciphertext, c.aad(p.Sequence))
	if e != nil {
		return nil, ErrProtocol
	}
	c.sequence = p.Sequence
	return data, nil
}
