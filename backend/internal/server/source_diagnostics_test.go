package server

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestSourceErrorTextPreservesCauseWithoutURLOrCredential(t *testing.T) {
	err := &url.Error{Op: "Get", URL: "https://example.test/api?token=fake-token", Err: errors.New("tls handshake failed for fake-token")}
	got := sourceErrorText(err, "fake-token")
	if !strings.Contains(got, "tls handshake failed") || strings.Contains(got, "fake-token") || strings.Contains(got, "example.test") {
		t.Fatalf("unexpected source diagnostic: %q", got)
	}
}
