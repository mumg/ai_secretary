package server

import (
	"regexp"
	"strconv"
	"strings"
)

var numberedChatSummarySection = regexp.MustCompile(`(?:^|[ \t])\(([1-9][0-9]?)\)[ \t]+(\p{L}[^:\n]{1,99}):[ \t]*`)

// Only explicit consecutive topic labels are presented as headings. This is a
// compatibility view for older single-paragraph summaries, not topic inference.
// Existing Markdown, quotes, message text and the stored original stay intact.
func formatChatSummary(summary string) string {
	text := strings.TrimSpace(summary)
	if strings.ContainsAny(text, "\r\n") || strings.Contains(text, "```") {
		return text
	}
	matches := numberedChatSummarySection.FindAllStringSubmatchIndex(text, -1)
	if len(matches) < 2 {
		return text
	}
	for i, m := range matches {
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		title := strings.TrimSpace(text[m[4]:m[5]])
		if n != i+1 {
			return text
		}
		switch strings.ToLower(title) {
		case "http", "https", "mailto", "ftp", "file", "data", "javascript":
			return text
		}
	}
	parts := []string{}
	if intro := strings.TrimSpace(text[:matches[0][0]]); intro != "" {
		parts = append(parts, intro)
	}
	for i, m := range matches {
		end := len(text)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		parts = append(parts, "### "+strings.TrimSpace(text[m[4]:m[5]])+"\n\n"+strings.TrimSpace(text[m[1]:end]))
	}
	return strings.Join(parts, "\n\n")
}

func chatSummaryPresentation(row M) M {
	if strings.HasPrefix(str(row, "topic_summary_version"), chatSummaryRevision) {
		row["summary"] = formatChatSummary(str(row, "summary"))
	}
	return row
}
