package server

import "sort"

// Keep primary meeting dates visible even when the body budget reduces long
// transcripts to excerpts. A newer forwarded email is not a newer meeting.
func chatArchivePrimarySources(records []M) []M {
	sources := []M{}
	for _, record := range records {
		if record["event_type"] != "meeting_transcript" {
			continue
		}
		source := pick(record, "reference_id", "kind", "event_type", "occurred_at")
		source["subject"] = bounded(str(record, "subject"), 160)
		sources = append(sources, source)
	}
	sort.SliceStable(sources, func(i, j int) bool {
		left, right := timestamp(sources[i]["occurred_at"]), timestamp(sources[j]["occurred_at"])
		return left != nil && (right == nil || left.After(*right))
	})
	return sources
}

type chatRetrievalSearchState struct{ lexical, hybrid bool }

func (s *chatRetrievalSearchState) observe(result M) {
	s.lexical = s.lexical || result["mode"] == "lexical"
	s.hybrid = s.hybrid || result["mode"] == "hybrid"
}

func (s chatRetrievalSearchState) result() (string, string) {
	if s.hybrid {
		if s.lexical {
			return "hybrid", partialSemanticSearchWarning
		}
		return "hybrid", ""
	}
	return "lexical", semanticSearchWarning
}
