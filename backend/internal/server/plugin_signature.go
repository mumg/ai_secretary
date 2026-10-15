package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Wire format is specified by plugin-sdk/SIGNATURE.md and checked against the
// canonical JavaScript implementation using shared signature vectors.
func pluginRequestSignature(secret, timestamp, nonce, method, escapedPath string, body []byte) []byte {
	digest := sha256.Sum256(body)
	canonical := strings.Join([]string{timestamp, nonce, method, escapedPath, hex.EncodeToString(digest[:])}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(canonical))
	return mac.Sum(nil)
}
