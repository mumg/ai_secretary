package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type terminologyRule struct {
	TermID, VariantID, Canonical, Value, Kind, Policy string
	Revision                                          int
}

// The correction path only reads confirmed terms. A document must still be
// enabled, current and readable; trusted correspondence also supplies evidence.
// A transcript can never teach the dictionary.
func (q *request) transcriptTerminology(event M) []terminologyRule {
	projects := []string{}
	for _, row := range q.rows(`SELECT project_id::text AS project_id FROM communication_thread_projects
		WHERE source_id=$1 AND thread_external_id=$2 AND project_id IS NOT NULL`, event["source_id"], event["thread_external_id"]) {
		projects = append(projects, str(row, "project_id"))
	}
	where, _ := q.ragScope(nil, true)
	rows := q.rows(`SELECT t.id AS term_id,t.canonical,t.revision,v.id AS variant_id,v.value,v.kind,v.policy
		FROM terminology_terms t JOIN terminology_variants v ON v.term_id=t.id
		WHERE t.status='CONFIRMED' AND (v.status='CONFIRMED' OR (v.status='HYPOTHESIS' AND v.origin='generated'))
		AND (t.project_id IS NULL OR t.project_id::text=ANY($1::text[]))
		AND (t.origin='manual' OR EXISTS(
		  SELECT 1 FROM terminology_evidence e JOIN terminology_sources ts ON ts.document_id=e.document_id
		  JOIN rag_documents d ON d.id=e.document_id
		  WHERE e.term_id=t.id AND e.active AND ts.enabled AND d.version=e.document_version
		  AND `+terminologyOriginalDocumentSQL+` AND `+where+`)
        OR EXISTS(SELECT 1 FROM terminology_message_evidence me JOIN communication_events e ON e.id=me.event_id
          WHERE me.term_id=t.id AND me.active AND me.event_version=`+terminologyMessageFingerprintSQL+`
          AND `+terminologyMessageTrustedSQL+`
          AND (t.project_id IS NULL OR t.project_id::text=ANY(communication_projects(e.source_id,e.thread_external_id)))))
		ORDER BY t.id,v.id`, projects)
	rules := make([]terminologyRule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, terminologyRule{str(row, "term_id"), str(row, "variant_id"),
			str(row, "canonical"), str(row, "value"), str(row, "kind"), str(row, "policy"), int(num(row, "revision"))})
	}
	return rules
}

func termBoundary(body string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(body[:start])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return false
		}
	}
	if end < len(body) {
		r, _ := utf8.DecodeRuneInString(body[end:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			return false
		}
	}
	return true
}

func protectedTermFragment(s string) bool {
	return strings.ContainsAny(s, "@:/\\#") || regexp.MustCompile(`\d`).MatchString(s)
}

func termPosition(body string, start, end int) M {
	return M{"start": utf8.RuneCountInString(body[:start]),
		"end":        utf8.RuneCountInString(body[:end]),
		"byte_start": start, "byte_end": end}
}

func correctionBodyRanges(body string) [][2]int {
	return asrSpeechRanges(body)
}

type termHit struct {
	Start, End int
	Rules      []terminologyRule
}

func applyTermCorrections(body string, rules []terminologyRule) (string, []M, []M) {
	hits := map[[2]int][]terminologyRule{}
	for _, bounds := range correctionBodyRanges(body) {
		segment := body[bounds[0]:bounds[1]]
		for _, rule := range rules {
			if rule.Policy == "BLOCK" || rule.Value == "" || strings.EqualFold(rule.Value, rule.Canonical) || protectedTermFragment(rule.Value) {
				continue
			}
			pattern, err := regexp.Compile(`(?i)` + regexp.QuoteMeta(rule.Value))
			if err != nil {
				continue
			}
			for _, loc := range pattern.FindAllStringIndex(segment, -1) {
				start, end := bounds[0]+loc[0], bounds[0]+loc[1]
				if termBoundary(body, start, end) {
					key := [2]int{start, end}
					hits[key] = append(hits[key], rule)
				}
			}
		}
	}
	ordered := make([]termHit, 0, len(hits))
	for key, matching := range hits {
		ordered = append(ordered, termHit{key[0], key[1], matching})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Start == ordered[j].Start {
			return ordered[i].End > ordered[j].End
		}
		return ordered[i].Start < ordered[j].Start
	})
	result := strings.Builder{}
	replacements, ambiguous := []M{}, []M{}
	last := 0
	occupied := 0
	for _, hit := range ordered {
		if hit.Start < occupied {
			continue
		}
		occupied = hit.End
		unique := map[string]terminologyRule{}
		for _, rule := range hit.Rules {
			previous, exists := unique[rule.TermID]
			if !exists || (previous.Policy != "AUTO" && rule.Policy == "AUTO") {
				unique[rule.TermID] = rule
			}
		}
		original := body[hit.Start:hit.End]
		if len(unique) != 1 {
			entry := termPosition(body, hit.Start, hit.End)
			entry["original"], entry["reason"] = original, "conflicting_terms"
			ambiguous = append(ambiguous, entry)
			continue
		}
		var rule terminologyRule
		for _, value := range unique {
			rule = value
		}
		if rule.Policy != "AUTO" {
			entry := termPosition(body, hit.Start, hit.End)
			entry["original"], entry["candidate"], entry["term_id"], entry["reason"] =
				original, rule.Canonical, rule.TermID, "confirmation_required"
			ambiguous = append(ambiguous, entry)
			continue
		}
		result.WriteString(body[last:hit.Start])
		result.WriteString(rule.Canonical)
		entry := termPosition(body, hit.Start, hit.End)
		entry["original"], entry["corrected"] = original, rule.Canonical
		entry["term_id"], entry["variant_id"] = rule.TermID, rule.VariantID
		entry["term_revision"] = rule.Revision
		entry["confidence"], entry["confidence_kind"] = 1.0, "rule_match_score"
		entry["reason"] = "confirmed_explicit_variant"
		replacements = append(replacements, entry)
		last = hit.End
	}
	result.WriteString(body[last:])
	ambiguous = append(ambiguous, pronunciationSuggestions(body, rules, replacements, ambiguous)...)
	return result.String(), replacements, ambiguous
}

var correctionWord = regexp.MustCompile(`[\p{L}]+`)

func pronunciationSuggestions(body string, rules []terminologyRule, replacements, existing []M) []M {
	proposals := []M{}
	occupied := append(append([]M{}, replacements...), existing...)
	for _, bounds := range correctionBodyRanges(body) {
		segment := body[bounds[0]:bounds[1]]
		words := correctionWord.FindAllStringIndex(segment, -1)
		for i := range words {
			for count := 1; count <= 3 && i+count <= len(words); count++ {
				start := bounds[0] + words[i][0]
				end := bounds[0] + words[i+count-1][1]
				fragment := body[start:end]
				if end-start > 80 || !termBoundary(body, start, end) || protectedTermFragment(fragment) {
					continue
				}
				collision := false
				for _, hit := range occupied {
					if start < int(num(hit, "byte_end")) && end > int(num(hit, "byte_start")) {
						collision = true
						break
					}
				}
				if collision {
					continue
				}
				got := compactReading(fragment)
				if utf8.RuneCountInString(got) < 5 {
					continue
				}
				bestDistance := 3
				var best terminologyRule
				conflict := false
				for _, rule := range rules {
					if rule.Policy == "BLOCK" || rule.Kind != "pronunciation" || rule.Value == "" || !strings.ContainsAny(rule.Value, "абвгдежзийклмнопрстуфхцчшщыэюя") {
						continue
					}
					want := compactReading(rule.Value)
					if got == want || absInt(utf8.RuneCountInString(got)-utf8.RuneCountInString(want)) > 2 {
						continue
					}
					distance := readingDistance(got, want)
					limit := 1
					if utf8.RuneCountInString(want) > 10 {
						limit = 2
					}
					if distance > limit {
						continue
					}
					if distance < bestDistance {
						bestDistance, best, conflict = distance, rule, false
					} else if distance == bestDistance && best.TermID != rule.TermID {
						conflict = true
					}
				}
				if bestDistance < 3 {
					reason := "phonetic_near_match"
					if conflict {
						reason = "conflicting_phonetic_candidates"
					}
					proposal := termPosition(body, start, end)
					proposal["original"], proposal["candidate"] = fragment, best.Canonical
					proposal["term_id"], proposal["reason"] = best.TermID, reason
					proposals = append(proposals, proposal)
					occupied = append(occupied, proposal)
					if len(proposals) >= 30 {
						return proposals
					}
				}
			}
		}
	}
	return proposals
}

func compactReading(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) {
			if r == 'ё' {
				r = 'е'
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func readingDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i, left := range x {
		next := make([]int, len(y)+1)
		next[0] = i + 1
		for j, right := range y {
			cost := 0
			if left != right {
				cost = 1
			}
			next[j+1] = min(next[j]+1, prev[j+1]+1, prev[j]+cost)
		}
		prev = next
	}
	return prev[len(y)]
}

func (q *request) correctedTranscript(event M) M {
	if event["event_type"] != "meeting_transcript" {
		return event
	}
	rules := q.transcriptTerminology(event)
	asrLexicon()
	encoded, err := json.Marshal([]any{rules, transcriptPostprocessFingerprint})
	check(err)
	sum := sha256.Sum256(encoded)
	digest := hex.EncodeToString(sum[:])
	body := str(event, "body")
	corrected, replacements, ambiguous := applyTranscriptCorrections(body, rules)
	if q.workflowRun == nil || q.workflowRun["mode"] != "simulation" {
		q.exec(`INSERT INTO transcript_corrections(event_id,original_hash,dictionary_hash,corrected_body,replacements,ambiguous)
			VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(event_id,original_hash,dictionary_hash) DO NOTHING`,
			event["id"], event["content_hash"], digest, corrected, must(json.Marshal(replacements)), must(json.Marshal(ambiguous)))
		rows := q.rows(`SELECT id,corrected_body,replacements FROM transcript_corrections
			WHERE event_id=$1 AND original_hash=$2 AND dictionary_hash=$3`, event["id"], event["content_hash"], digest)
		if len(rows) == 1 {
			corrected = q.effectiveCorrection(body, rows[0])
		}
	}
	copy := workflowClone(event)
	copy["body"] = corrected
	return copy
}

func transcriptReplacementKey(replacement M) string {
	return hash([]any{replacement["byte_start"], replacement["byte_end"], replacement["original"], replacement["corrected"]})
}

func (q *request) transcriptCorrectionFeedback(correction M) []M {
	// A new dictionary or bundled-rules fingerprint creates a new correction
	// row. Carry feedback only for the identical edit in the identical source.
	decisions := map[string]M{}
	for _, row := range q.rows(`SELECT r.value AS replacement,f.accepted,f.created_at
		FROM transcript_corrections c
		JOIN transcript_corrections active_correction ON active_correction.id=$1 AND active_correction.event_id=c.event_id AND active_correction.original_hash=c.original_hash
		CROSS JOIN LATERAL jsonb_array_elements(c.replacements::jsonb) WITH ORDINALITY AS r(value,ordinal)
		JOIN transcript_correction_feedback f ON f.correction_id=c.id AND f.replacement_index=r.ordinal-1
		ORDER BY f.created_at,(c.id=$1)`, correction["id"]) {
		decisions[transcriptReplacementKey(obj(row, "replacement"))] = row
	}
	feedback := []M{}
	for index, replacement := range workflowRecords(correction["replacements"]) {
		if decision := decisions[transcriptReplacementKey(replacement)]; decision != nil {
			feedback = append(feedback, M{"replacement_index": index, "accepted": decision["accepted"], "created_at": decision["created_at"]})
		}
	}
	return feedback
}

func (q *request) effectiveCorrection(original string, correction M) string {
	rejected := map[int]bool{}
	for _, row := range q.transcriptCorrectionFeedback(correction) {
		if !boolean(row, "accepted") {
			rejected[int(num(row, "replacement_index"))] = true
		}
	}
	if len(rejected) == 0 {
		return str(correction, "corrected_body")
	}
	var result strings.Builder
	last := 0
	for index, value := range array(correction["replacements"]) {
		replacement, ok := value.(map[string]any)
		if !ok {
			continue
		}
		start, end := int(num(replacement, "byte_start")), int(num(replacement, "byte_end"))
		if start < last || end > len(original) || end < start {
			continue
		}
		result.WriteString(original[last:start])
		if rejected[index] {
			result.WriteString(original[start:end])
		} else {
			result.WriteString(str(replacement, "corrected"))
		}
		last = end
	}
	result.WriteString(original[last:])
	return result.String()
}
