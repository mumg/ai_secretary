//go:build regression

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This suite is local-only. It is deliberately excluded from the default Go
// test build (and GitHub Actions) but runs from scripts/precommit.sh.
func TestReportedProcessingRegressions(t *testing.T) {
	directory := filepath.Join("..", "..", "..", "regression", "cases")
	files, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("reported regression cases unavailable: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			var tc struct {
				ID               string `json:"id"`
				ReportedBehavior string `json:"reported_behavior"`
				ExpectedBehavior string `json:"expected_behavior"`
				Event            struct {
					Direction    string `json:"direction"`
					Body         string `json:"body"`
					Participants []M    `json:"participants"`
				} `json:"event"`
				UserIdentity struct {
					Names     []string `json:"names"`
					Addresses []string `json:"addresses"`
				} `json:"user_identity"`
				Candidate     M    `json:"candidate"`
				ExpectedTasks *int `json:"expected_tasks"`
			}
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(content, &tc); err != nil {
				t.Fatal(err)
			}
			if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Event.Body == "" || len(tc.UserIdentity.Addresses) == 0 || tc.ExpectedTasks == nil {
				t.Fatal("incomplete regression case")
			}
			s := testServer(t)
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
			policyJob(t, s, func(q *request) {
				event := q.insert("communication_events", M{
					"source_id": "mail", "source_type": "imap", "external_id": tc.ID,
					"event_type": "email", "direction": tc.Event.Direction,
					"body": tc.Event.Body, "participants": tc.Event.Participants,
					"occurred_at": time.Now().UTC(), "content_hash": tc.ID,
				})
				candidate := tc.Candidate
				candidate["priority"] = "NORMAL"
				candidate["confidence"] = 0.99
				q.taskCandidate(event, candidate, M{"eligible": true}, tc.UserIdentity.Addresses, tc.UserIdentity.Names, obj(q.settings(), "llm"))
				if got := len(q.rows("SELECT id FROM tasks")); got != *tc.ExpectedTasks {
					t.Fatalf("created %d tasks, want %d: %s", got, *tc.ExpectedTasks, tc.ExpectedBehavior)
				}
			})
		})
	}
}
