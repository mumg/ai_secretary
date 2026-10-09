package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// Split on utterance boundaries whenever possible. Concatenating the chunks
// reproduces the stored transcript byte for byte: no head or tail is dropped.
func meetingTranscriptChunks(body string, limit int) []string {
	if body == "" {
		return nil
	}
	var chunks []string
	var current strings.Builder
	currentRunes := 0
	flush := func() {
		if current.Len() > 0 {
			chunks = append(chunks, current.String())
			current.Reset()
			currentRunes = 0
		}
	}
	for _, utterance := range strings.SplitAfter(body, "\n\n") {
		if utterance == "" {
			continue
		}
		runes := []rune(utterance)
		for len(runes) > 0 {
			space := limit - currentRunes
			if space == 0 {
				flush()
				space = limit
			}
			if len(runes) <= space {
				current.WriteString(string(runes))
				currentRunes += len(runes)
				break
			}
			if current.Len() > 0 {
				flush()
				continue
			}
			current.WriteString(string(runes[:space]))
			currentRunes += space
			runes = runes[space:]
			flush()
		}
	}
	flush()
	return chunks
}

func meetingSummaryInputLimit(contextLength int) int {
	return min(3500, max(1800, (contextLength-2048)))
}

// Leave room for the answer while admitting transcripts that fit in a single
// model request. The byte estimate is deliberately stricter than the observed
// tokenization of Russian meeting transcripts.
func meetingTranscriptFits(body string, contextLength int) bool {
	return len([]rune(body)) <= 1800
}

func meetingFactGroups(facts []M, limit int) [][]M {
	if len(facts) == 0 {
		return [][]M{{}}
	}
	var groups [][]M
	var group []M
	weight := 0
	for _, fact := range facts {
		encoded, _ := json.Marshal(fact)
		if len(group) > 0 && weight+len(encoded) > limit {
			groups = append(groups, group)
			group = nil
			weight = 0
		}
		group = append(group, fact)
		weight += len(encoded)
	}
	if len(group) > 0 {
		groups = append(groups, group)
	}
	return groups
}

func (q *request) summarizeMeeting(event M, contextLength int) M {
	q.analysisRunState(event["id"], "meeting_summary", "notes", "0", "running", str(event, "subject"))
	var call func(string, any, string, string) M
	call = func(prompt string, input any, schema, purpose string) M {
		encoded, _ := json.Marshal(input)
		key := fmt.Sprintf("%x", sha256.Sum256(encoded))
		answer, err := q.analysisStep(event["id"], purpose, "meeting", key, prompt, input, schema)
		if modelTimedOut(err) && schema == "" && purpose == "meeting_summary" {
			return M{"_timed_out": true}
		}
		if modelTimedOut(err) && schema == "MeetingSummaryFacts" {
			value := input.(M)
			fragment := str(value, "transcript")
			if len([]rune(fragment)) >= 700 {
				left, right := splitDocumentFragment(fragment)
				combined := []any{}
				for _, text := range []string{left, right} {
					part := M{}
					for field, item := range value {
						part[field] = item
					}
					part["transcript"] = text
					result := call(prompt, part, schema, purpose)
					facts, _ := result["facts"].([]any)
					combined = append(combined, facts...)
				}
				return M{"facts": combined}
			}
		}
		return must(answer, err)
	}
	result := summarizeMeetingWith(event, contextLength, func(prompt string, input any, schema, purpose string) M {
		return call(prompt, input, schema, purpose)
	})
	q.finishAnalysisRun(event["id"], "meeting_summary")
	return result
}

func summarizeMeetingWith(event M, contextLength int, call func(string, any, string, string) M) M {
	body := str(event, "body")
	if strings.TrimSpace(body) == "" {
		panic(fmt.Errorf("empty meeting transcript"))
	}
	if meetingTranscriptFits(body, contextLength) {
		answer := call(str(obj(llmDefinitions, "prompts"), "meeting_summary_direct"), body, "", "meeting_summary")
		if answer["_timed_out"] != true {
			summary := strings.TrimSpace(str(answer, "answer"))
			if summary == "" {
				panic(fmt.Errorf("empty meeting summary"))
			}
			return M{"summary": summary, "decisions": []string{}, "agreements": []string{}}
		}
	}
	limit := meetingSummaryInputLimit(contextLength)
	chunks := meetingTranscriptChunks(body, limit)
	facts := []M{}
	for i, chunk := range chunks {
		answer := call(str(obj(llmDefinitions, "prompts"), "meeting_summary_facts"), M{
			"title": event["subject"], "transcript": chunk, "part": i + 1, "parts": len(chunks),
		}, "MeetingSummaryFacts", "meeting_summary_facts")
		items, _ := answer["facts"].([]any)
		for _, item := range items {
			fact := obj(M{"fact": item}, "fact")
			evidence := clean(str(fact, "evidence"))
			if evidence == "" || !strings.Contains(clean(chunk), evidence) {
				continue
			}
			facts = append(facts, M{"kind": fact["kind"], "text": bounded(str(fact, "text"), 1200), "evidence": bounded(evidence, 500)})
		}
	}
	groups := meetingFactGroups(facts, limit)
	results := make([]M, 0, len(groups))
	for _, group := range groups {
		results = append(results, call(str(obj(llmDefinitions, "prompts"), "meeting_summary"), M{
			"title": event["subject"], "facts": group, "partial": len(groups) > 1,
		}, "MeetingSummaryResult", "meeting_summary"))
	}
	for len(results) > 1 {
		merged := make([]M, 0, (len(results)+1)/2)
		for i := 0; i < len(results); i += 2 {
			if i+1 == len(results) {
				merged = append(merged, results[i])
				continue
			}
			merged = append(merged, call(str(obj(llmDefinitions, "prompts"), "meeting_summary"), M{
				"title": event["subject"], "partial_summaries": results[i : i+2], "partial": false,
			}, "MeetingSummaryResult", "meeting_summary"))
		}
		results = merged
	}
	result := results[0]
	if strings.TrimSpace(str(result, "summary")) == "" {
		panic(fmt.Errorf("empty meeting summary"))
	}
	return result
}
