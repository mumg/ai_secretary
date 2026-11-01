//go:build live_llm

package server

import (
	"regexp"
	"strings"
	"testing"
)

func TestLiveMTSChatSummaryHasMarkdownSections(t *testing.T) {
	s := livePreviewServer(t)
	id := syntheticSummaryThread(t, s)
	if !s.processThreadTopics(t.Context()) {
		t.Fatal("connected model did not process synthetic chat")
	}
	policyJob(t, s, func(q *request) {
		row := q.get("conversation_threads", id)
		summary := str(row, "summary")
		if row["topic_summary_status"] != "READY" {
			t.Fatalf("summary failed: %s", str(row, "topic_summary_error"))
		}
		if !regexp.MustCompile(`(?m)^#{2,3} `).MatchString(summary) || !regexp.MustCompile(`(?m)^[-*] `).MatchString(summary) {
			t.Fatalf("connected model returned an unstructured summary: %s", summary)
		}
		for _, fact := range []string{"DEMO-42", "503"} {
			if !strings.Contains(summary, fact) {
				t.Errorf("formatting lost source fact %q", fact)
			}
		}
		t.Logf("Structured synthetic summary: %s", summary)
	})
}
