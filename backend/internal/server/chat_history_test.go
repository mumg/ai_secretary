package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChatHistoryRotationKeepsNewestSegments(t *testing.T) {
	dir := t.TempDir()
	h := &chatHistory{dir: dir, requestID: "turn"}
	path := filepath.Join(dir, "history.jsonl")
	// Sparse files exercise the real production threshold without generating a
	// quarter gigabyte of chat data.
	for i := 0; i <= chatHistoryFiles; i++ {
		h.event("chat.update", M{"turn": i})
		if i != chatHistoryFiles {
			if err := os.Truncate(path, chatHistorySize); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := 0; i < chatHistoryFiles; i++ {
		name := path
		if i > 0 {
			name = fmt.Sprintf("%s.%d", path, i)
		}
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		var row struct{ Data struct{ Turn int } }
		err = json.NewDecoder(f).Decode(&row)
		f.Close()
		if err != nil || row.Data.Turn != chatHistoryFiles-i {
			t.Fatalf("segment %d has turn %d: %v", i, row.Data.Turn, err)
		}
	}
	if _, err := os.Stat(fmt.Sprintf("%s.%d", path, chatHistoryFiles)); !os.IsNotExist(err) {
		t.Fatalf("unexpected oldest segment: %v", err)
	}
}

func TestChatHistoryRetainsPartialResponseAcrossRetries(t *testing.T) {
	dir := t.TempDir()
	secret := "example-test-credential"
	h := &chatHistory{dir: dir, requestID: "turn", callID: "call", secret: secret}
	c := &llmErrorCapture{history: h, cfg: M{"api_key": secret}}
	first := strings.Repeat("x", (64<<10)-2) + secret + " ответ"
	c.start(1)
	for _, p := range []byte(first) {
		c.write([]byte{p})
	}
	c.start(2)
	c.write([]byte("частичный ответ"))
	c.finishHistoryAttempt()
	data, err := os.ReadFile(filepath.Join(dir, "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(secret)) {
		t.Fatal("credential in log")
	}
	var parts [3]strings.Builder
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte{'\n'}) {
		var row struct {
			Event string
			Data  struct {
				Attempt int
				Body    string
			}
		}
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		if row.Event == "llm.response" {
			parts[row.Data.Attempt].WriteString(row.Data.Body)
		}
	}
	if parts[1].String() != strings.ReplaceAll(first, secret, "[REDACTED]") || parts[2].String() != "частичный ответ" {
		t.Fatal("lost response content or retry boundary")
	}
}
