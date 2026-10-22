package server

import (
	"fmt"
	"strings"
)

func (q *request) summarizeMeeting(event M, contextLength int) M {
	return summarizeMeetingWith(event, contextLength, func(prompt string, input any, schema, purpose string) M {
		checks := workflowRecords(event["person_checks"])
		if event["person_checks"] == nil {
			checks = q.transcriptPersonChecks(event)
		}
		prompt += "\n\n" + directoryPrompt(checks)
		return must(q.analysisValue(AnalysisRequest{Scope: &AnalysisScope{ID: event["id"], Key: "meeting"}, Retry: AnalysisRetry{Kind: RetryEvent, ID: event["id"]}, Purpose: AnalysisPurpose(purpose), Prompt: prompt, Schema: schema, Input: input}))
	})
}

func summarizeMeetingWith(event M, _ int, call func(string, any, string, string) M) M {
	body := str(event, "body")
	if strings.TrimSpace(body) == "" {
		panic(fmt.Errorf("empty meeting transcript"))
	}
	answer := call(str(obj(llmDefinitions, "prompts"), "meeting_summary_direct"), body, "", "meeting_summary")
	summary := strings.TrimSpace(str(answer, "answer"))
	if summary == "" {
		panic(fmt.Errorf("empty meeting summary"))
	}
	return M{"summary": summary, "decisions": []string{}, "agreements": []string{}}
}
