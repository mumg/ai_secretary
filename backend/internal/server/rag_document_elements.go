package server

import (
	"regexp"
	"strings"
)

// A YAML architecture model lists its elements as "- id: X" items that also
// carry a name. The server collects these IDs so document analysis can be
// split into portions and checked for elements that no card mentions.
// Technology entries keyed by generated UUIDs and references without a name
// (dependencies, roles) are not elements of their own.
const knowledgeElementPortion = 10

var (
	knowledgeElementItem = regexp.MustCompile(`^(\s*)-\s+(id:\s*)(.*)$`)
	knowledgeElementUUID = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

func documentKnowledgeElements(title, content string) []string {
	lower := strings.ToLower(title)
	if !strings.HasSuffix(lower, ".yaml") && !strings.HasSuffix(lower, ".yml") {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	elements, seen := []string{}, stringSet{}
	for i, line := range lines {
		match := knowledgeElementItem.FindStringSubmatchIndex(line)
		if match == nil {
			continue
		}
		dash, keyColumn := match[3]-match[2], match[4]
		id := knowledgeElementValue(line[match[6]:match[7]])
		if id == "" || knowledgeElementUUID.MatchString(id) || seen[id] {
			continue
		}
		named := false
		for _, next := range lines[i+1:] {
			trimmed := strings.TrimSpace(next)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			indent := len(next) - len(strings.TrimLeft(next, " \t"))
			if indent <= dash {
				break
			}
			if indent == keyColumn && strings.HasPrefix(trimmed, "name:") {
				named = true
				break
			}
		}
		if named {
			seen[id] = true
			elements = append(elements, id)
		}
	}
	return elements
}

func knowledgeElementValue(raw string) string {
	value := strings.TrimSpace(raw)
	if value != "" && value[0] != '"' && value[0] != '\'' {
		if comment := strings.Index(value, " #"); comment >= 0 {
			value = value[:comment]
		}
	}
	return strings.Trim(strings.TrimSpace(value), `"'`)
}

func knowledgeElementPortions(elements []string) [][]string {
	if len(elements) <= knowledgeElementPortion+2 {
		// A small document is analyzed in one pass without a focus.
		return [][]string{elements}
	}
	portions := [][]string{}
	for start := 0; start < len(elements); start += knowledgeElementPortion {
		portions = append(portions, elements[start:min(start+knowledgeElementPortion, len(elements))])
	}
	return portions
}

func knowledgeUncoveredElements(elements []string, notes []M) []string {
	var text strings.Builder
	for _, note := range notes {
		text.WriteString(str(note, "key") + "\n" + str(note, "title") + "\n" + str(note, "content") + "\n")
	}
	all := text.String()
	missing := []string{}
	for _, id := range elements {
		if !strings.Contains(all, id) {
			missing = append(missing, id)
		}
	}
	return missing
}
