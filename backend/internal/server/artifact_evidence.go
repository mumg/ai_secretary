package server

import (
	"regexp"
	"strings"
)

var artifactMarkdownPrefix = regexp.MustCompile(`^(?:#{1,6}\s+|[-*•]\s+|[0-9]+[.)]\s+)`)

// Normalize presentation markup, never facts, numbers or substantive wording.
func artifactEvidenceText(text string) string {
	text = strings.TrimSpace(text)
	text = artifactMarkdownPrefix.ReplaceAllString(text, "")
	text = strings.NewReplacer("**", "", "__", "", "`", "").Replace(text)
	for _, prefix := range []string{"Презентация:", "Presentation:"} {
		text = strings.TrimPrefix(text, prefix)
	}
	return strings.Join(strings.Fields(strings.Trim(text, " |")), " ")
}

func artifactEvidenceTexts(value M) []string {
	texts := []string{}
	var collect func(any)
	collect = func(v any) {
		switch x := v.(type) {
		case string:
			texts = append(texts, artifactEvidenceText(x))
		case map[string]any:
			for _, child := range x {
				collect(child)
			}
		case []any:
			cells := []string{}
			for _, child := range x {
				collect(child)
				if cell, ok := child.(string); ok {
					cells = append(cells, artifactEvidenceText(cell))
				}
			}
			// A table row/header is evidence as a row, not unrelated cells
			// gathered from different slides.
			if len(cells) == len(x) && len(cells) > 0 {
				texts = append(texts, strings.Join(cells, " | "))
			}
		}
	}
	collect(map[string]any(workflowClone(value)))
	return texts
}

func artifactEvidenceContains(texts []string, quote string) bool {
	quote = artifactEvidenceText(quote)
	for _, text := range texts {
		if quote != "" && strings.Contains(text, quote) {
			return true
		}
	}
	return false
}

// Collect every independent finding before deciding what failed. A malformed
// quote cannot erase another line whose required original is demonstrably absent.
func artifactContentEvidence(lines []M, value, review M) M {
	texts := artifactEvidenceTexts(value)
	checks := workflowRecords(review["coverage"])
	errors, missing, supported := []M{}, []M{}, []M{}
	seen := map[int]bool{}
	for _, check := range checks {
		i := int(num(check, "line_id")) - 1
		if i < 0 || i >= len(lines) || seen[i] {
			errors = append(errors, M{"line_id": check["line_id"], "error": "Проверка содержания пропустила или повторила строку поручения"})
			continue
		}
		seen[i] = true
		line := lines[i]
		switch check["status"] {
		case "missing":
			missing = append(missing, M{"line_id": line["line_id"], "text": line["text"], "reason": check["reason"], "original_absent": !artifactEvidenceContains(texts, str(line, "text"))})
		case "instruction":
			if strings.TrimSpace(str(check, "reason")) == "" {
				errors = append(errors, M{"line_id": line["line_id"], "error": "Не обоснована проверка инструкции"})
			}
		case "supported":
			quote := str(check, "quote")
			if strings.TrimSpace(quote) == "" {
				quote = str(line, "text")
			}
			if artifactEvidenceContains(texts, quote) {
				supported = append(supported, check)
			} else {
				errors = append(errors, M{"line_id": line["line_id"], "text": line["text"], "quote": check["quote"], "error": "Цитата проверки отсутствует в сохранённом содержимом: " + str(line, "text")})
			}
		default:
			errors = append(errors, M{"line_id": line["line_id"], "error": "Не определён результат проверки строки поручения"})
		}
	}
	for i, line := range lines {
		if !seen[i] {
			errors = append(errors, M{"line_id": line["line_id"], "text": line["text"], "error": "Проверка содержания не охватила все строки поручения"})
		}
	}
	return M{"supported": supported, "missing": missing, "review_errors": errors, "reported_issues": review["issues"], "faithful": review["faithful"]}
}

// Compare by stable slide ID, so reordering slides is not a content mutation.
// The delta contains only actual content changes, never coordinates or fonts.
func artifactContentDelta(before, after M) []M {
	a, b := artifactContentReviewValue(before), artifactContentReviewValue(after)
	old := map[string]M{}
	for _, s := range workflowRecords(a["slides"]) {
		old[str(s, "id")] = s
	}
	delta := []M{}
	for _, s := range workflowRecords(b["slides"]) {
		id := str(s, "id")
		if hash(old[id]) != hash(s) {
			delta = append(delta, M{"slide_id": id, "before": old[id], "after": s})
		}
		delete(old, id)
	}
	for id, s := range old {
		delta = append(delta, M{"slide_id": id, "before": s, "after": nil})
	}
	return delta
}

// Only unresolved evidence is retried on an unchanged snapshot. Valid findings
// from the first verdict remain attached to that snapshot, including issues.
func artifactEvidenceRepairLines(lines []M, evidence M) []M {
	wanted := map[int]bool{}
	for _, item := range workflowRecords(evidence["review_errors"]) {
		wanted[int(num(item, "line_id"))] = true
	}
	result := []M{}
	for _, line := range lines {
		if wanted[int(num(line, "line_id"))] {
			result = append(result, line)
		}
	}
	return result
}

func artifactMergeEvidenceReview(previous, update M, requested []M) M {
	merged := workflowClone(previous)
	allowed, replacements := map[int]bool{}, map[int]M{}
	for _, line := range requested {
		allowed[int(num(line, "line_id"))] = true
	}
	for _, item := range workflowRecords(update["coverage"]) {
		id := int(num(item, "line_id"))
		if allowed[id] {
			replacements[id] = item
		}
	}
	items := []M{}
	seen := map[int]bool{}
	for _, item := range workflowRecords(merged["coverage"]) {
		id := int(num(item, "line_id"))
		if allowed[id] && seen[id] {
			continue
		}
		seen[id] = true
		if replacement := replacements[id]; replacement != nil {
			item = replacement
		}
		items = append(items, item)
	}
	for _, line := range requested {
		id := int(num(line, "line_id"))
		if !seen[id] && replacements[id] != nil {
			items = append(items, replacements[id])
		}
	}
	merged["coverage"] = items
	issues := stringsArray(merged["issues"])
	for _, issue := range stringsArray(update["issues"]) {
		if !slicesContains(issues, issue) {
			issues = append(issues, issue)
		}
	}
	merged["issues"] = issues
	merged["faithful"] = previous["faithful"] == true && update["faithful"] == true
	return merged
}

func slicesContains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
