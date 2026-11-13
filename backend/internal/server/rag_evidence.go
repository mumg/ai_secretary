package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Source IDs and versions are server-owned. Only resources already read during
// this analysis are available; a model cannot cite an arbitrary path or URL.
func knowledgeEvidenceSource(id, version, path, text string) M {
	lines := strings.Split(text, "\n")
	var numbered strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&numbered, "%d\t%s\n", i+1, line)
	}
	return M{"source_id": id, "version": version, "path": path, "text": text, "numbered_text": numbered.String(), "line_count": len(lines)}
}

func knowledgeEvidenceRecords(value any) ([]M, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var records []M
	err = json.Unmarshal(encoded, &records)
	return records, err
}

func resolveKnowledgeEvidence(result M, sources map[string]M) ([]M, []M) {
	notes, issues := []M{}, []M{}
	seen := map[string]bool{}
	totalCharacters := 0
	rawNotes, err := knowledgeEvidenceRecords(result["notes"])
	if err != nil {
		return notes, []M{{"note": -1, "evidence": -1, "reason": "Invalid knowledge notes structure"}}
	}
	for i, raw := range rawNotes {
		note := pick(raw, "key", "title", "content", "object_id", "aspects")
		details, quotes := []M{}, []string{}
		add := func(index int, reason string) {
			issues = append(issues, M{"note": i, "evidence": index, "reason": reason})
		}
		key := strings.TrimSpace(str(raw, "key"))
		if key == "" || len([]rune(key)) > 200 || seen[key] || strings.TrimSpace(str(raw, "title")) == "" || strings.TrimSpace(str(raw, "content")) == "" {
			add(-1, "Invalid document knowledge note")
		}
		seen[key] = true
		refs, err := knowledgeEvidenceRecords(raw["evidence"])
		if err != nil {
			add(-1, "Use structured source references, not generated quote strings")
			refs = nil
		}
		if len(refs) == 0 || len(refs) > 32 {
			add(-1, "Use 1 to 32 source line references")
		}
		anchored := false
		for j, ref := range refs {
			detail := pick(ref, "source_id", "version", "start_line", "end_line", "start_column", "end_column")
			source := sources[str(ref, "source_id")]
			start, end := int(num(ref, "start_line")), int(num(ref, "end_line"))
			reason := ""
			// One analysis reads one version of each source, so the version is
			// the server's; a miscopied 64-character digest is not an error.
			if source != nil {
				detail["version"] = source["version"]
			}
			switch {
			case source == nil:
				reason = "Source was not read in this analysis"
			case num(ref, "start_line") != float64(start) || num(ref, "end_line") != float64(end) || start < 1 || end < start || end > int(num(source, "line_count")):
				reason = "Invalid source line range"
			default:
				lines := strings.Split(str(source, "text"), "\n")[start-1 : end]
				startColumn, endColumn := int(num(ref, "start_column")), int(num(ref, "end_column"))
				if num(ref, "start_column") != float64(startColumn) || num(ref, "end_column") != float64(endColumn) || startColumn < 0 || endColumn < 0 || startColumn > len([]rune(lines[0]))+1 || endColumn > len([]rune(lines[len(lines)-1])) {
					reason = "Invalid source column range"
					break
				}
				runes := []rune(strings.Join(lines, "\n"))
				from, to := 0, len(runes)
				if startColumn > 0 {
					from = startColumn - 1
				}
				if endColumn > 0 {
					to -= len([]rune(lines[len(lines)-1])) - endColumn
				}
				if from > to {
					reason = "Invalid source column range"
					break
				}
				quote := string(runes[from:to])
				if strings.TrimSpace(quote) == "" {
					reason = "Source range is empty"
				} else if len([]rune(quote)) > 4000 {
					reason = "Source range exceeds 4000 characters; select smaller ranges"
				} else {
					detail["quote"], detail["path"] = quote, source["path"]
					quotes = append(quotes, quote)
					anchored = anchored || ref["source_id"] == "document"
				}
			}
			detail["matches_source"] = reason == ""
			if reason != "" {
				detail["error"] = reason
				add(j, reason)
			}
			details = append(details, detail)
		}
		if !anchored {
			add(-1, "Card needs at least one valid reference to the current document")
		}
		totalCharacters += len([]rune(str(note, "key")+str(note, "title")+str(note, "content"))) + 128
		for _, detail := range details {
			totalCharacters += len([]rune(str(detail, "quote")+str(detail, "path")+str(detail, "version"))) + 128
		}
		if totalCharacters > 40000 {
			add(-1, knowledgeOverflowReason)
		}
		note["evidence"], note["evidence_details"] = quotes, details
		notes = append(notes, note)
	}
	if len(notes) > 64 {
		for i := 64; i < len(notes); i++ {
			issues = append(issues, M{"note": i, "evidence": -1, "reason": knowledgeOverflowReason})
		}
	}
	return notes, issues
}

func knowledgeEvidenceFailure(doc M, notes, issues []M) *documentKnowledgeFailure {
	const message = "Document knowledge evidence reference is invalid"
	rejected := map[int]bool{}
	for _, issue := range issues {
		rejected[int(num(issue, "note"))] = true
	}
	cards := []M{}
	for i, note := range notes {
		if !rejected[i] {
			continue
		}
		if len(cards) == 3 {
			break
		}
		card := pick(note, "key", "title", "content")
		details := []M{}
		for _, original := range workflowRecords(note["evidence_details"]) {
			detail := pick(original, "source_id", "version", "start_line", "end_line", "start_column", "end_column", "path", "matches_source", "error")
			quote := str(original, "quote")
			detail["quote"], detail["truncated"] = bounded(quote, 2000), len([]rune(quote)) > 2000
			details = append(details, detail)
		}
		card["number"], card["evidence"] = i+1, details
		cards = append(cards, card)
	}
	snapshot := rejectedKnowledgeDiagnostic(doc, M{}, message)
	snapshot["cards"], snapshot["cards_truncated"], snapshot["issues"] = cards, len(rejected) > len(cards), issues
	return &documentKnowledgeFailure{message: message, diagnostic: snapshot}
}

const knowledgeOverflowReason = "Resolved evidence and cards exceed 40000 characters; use fewer or smaller ranges"

// knowledgeOverflowOnly reports a response whose only problem is its size:
// the cards that fit are valid and the rest belong to later portions.
func knowledgeOverflowOnly(notes, issues []M) ([]M, bool) {
	if len(issues) == 0 {
		return notes, false
	}
	over := map[int]bool{}
	for _, issue := range issues {
		if issue["reason"] != knowledgeOverflowReason || num(issue, "note") < 0 {
			return nil, false
		}
		over[int(num(issue, "note"))] = true
	}
	kept := []M{}
	for i, note := range notes {
		if !over[i] {
			kept = append(kept, note)
		}
	}
	return kept, len(kept) > 0
}

// knowledgeValidCards keeps the cards without issues once the model failed to
// repair its references. One card citing a whole section must not discard the
// analysis of a document: the dropped cards are reported and their objects are
// asked for again in portions. A malformed answer is never partially accepted.
func knowledgeValidCards(notes, issues []M) ([]M, []M, bool) {
	reasons := map[int][]string{}
	for _, issue := range issues {
		index := int(num(issue, "note"))
		if index < 0 || index >= len(notes) {
			return nil, nil, false
		}
		if reason := str(issue, "reason"); !slices.Contains(reasons[index], reason) {
			reasons[index] = append(reasons[index], reason)
		}
	}
	kept, dropped := []M{}, []M{}
	for i, note := range notes {
		if len(reasons[i]) == 0 {
			kept = append(kept, note)
			continue
		}
		dropped = append(dropped, M{"key": note["key"], "title": note["title"], "object_id": note["object_id"], "reasons": reasons[i]})
	}
	return kept, dropped, true
}
