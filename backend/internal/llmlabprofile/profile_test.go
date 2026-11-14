package llmlabprofile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrivateProfileRoundTripAndRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "model.json")
	p := Profile{Provider: "openai_compatible", BaseURL: "http://127.0.0.1:11434/v1", Model: "synthetic", APIKey: "synthetic-key", Settings: map[string]any{"thinking": float64(1)}}
	if err := Write(path, p); err != nil {
		t.Fatal(err)
	}
	read, err := Read(path)
	if err != nil || read.APIKey != p.APIKey || read.Model != p.Model {
		t.Fatal("private profile did not round trip", err)
	}
	if err := Write(path, Profile{Provider: "other", BaseURL: p.BaseURL, Model: p.Model}); err == nil {
		t.Fatal("overwrote existing private profile")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path); err == nil {
		t.Fatal("read credential file accessible to other users")
	}
}
