package server

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSignatureImageCandidatesOnlyUseOwnersSentImages(t *testing.T) {
	s := testServer(t)
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "logo.png")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	_, err = s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": true, "settings": M{"primary_smtp_address": "owner@example.test"}})
		for index, author := range []string{"owner@example.test", "owner@example.test", "outsider@example.test"} {
			event := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": fmt.Sprintf("sent-%d", index), "event_type": "email", "direction": "OUTGOING", "author": author, "participants": []M{{"address": author, "role": "from"}}, "body": "Sent", "occurred_at": time.Now().UTC(), "content_hash": fmt.Sprintf("sent-%d", index)})
			q.insert("attachments", M{"event_id": event["id"], "filename": "image001.png", "media_type": "image/png", "size_bytes": len(data), "sha256": digest, "storage_path": path})
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	items := call(t, s, "GET", "/api/v1/admin/signature-image-candidates", nil, 200).([]any)
	if len(items) != 1 {
		t.Fatalf("unexpected image candidates: %d", len(items))
	}
	image := items[0].(map[string]any)
	if image["uses"] != float64(2) || image["data"] != base64.StdEncoding.EncodeToString(data) || image["content_type"] != "image/png" {
		t.Fatalf("candidate did not match owner's sent image: %v", image)
	}
}
