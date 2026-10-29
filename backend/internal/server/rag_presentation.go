package server

import (
	"encoding/json"
	"strings"
)

func ragMarkdownList(items []any) (string, bool) {
	var out strings.Builder
	for _, value := range items {
		text, valid := value.(string)
		if item, ok := value.(map[string]any); ok {
			text, valid = item["text"].(string)
		}
		if !valid {
			return "", false
		}
		if text = strings.TrimSpace(text); text != "" {
			out.WriteString("- " + strings.ReplaceAll(text, "\n", "\n  ") + "\n")
		}
	}
	return out.String(), true
}

// Presentation is opt-in. Stored text, embeddings, hashes and the raw document
// API keep the original material; old indexed records need no reindexing.
func ragDocumentMarkdown(doc M) string {
	content := str(doc, "content")
	if str(obj(doc, "metadata"), "kind") != "analysis" {
		return content
	}
	switch str(obj(doc, "metadata"), "source_kind") {
	case "thread":
		start := strings.LastIndex(content, "\n[")
		prefix := ""
		if start >= 0 {
			prefix = strings.TrimSpace(content[:start])
			start++
		} else if strings.HasPrefix(content, "[") {
			start = 0
		} else {
			return content
		}
		var topics []M
		if json.Unmarshal([]byte(content[start:]), &topics) != nil || len(topics) == 0 {
			return content
		}
		var out strings.Builder
		out.WriteString(prefix)
		for _, topic := range topics {
			if str(topic, "title") == "" || str(topic, "current_state") == "" {
				return content
			}
			out.WriteString("\n\n## " + strings.ReplaceAll(str(topic, "title"), "\n", " ") + "\n\n" + str(topic, "current_state"))
			for _, section := range []struct{ key, title string }{{"decisions", "Решения"}, {"open_questions", "Открытые вопросы"}, {"next_steps", "Следующие шаги"}} {
				items, ok := topic[section.key].([]any)
				if !ok && topic[section.key] != nil {
					return content
				}
				list, valid := ragMarkdownList(items)
				if !valid {
					return content
				}
				if list != "" {
					out.WriteString("\n\n### " + section.title + "\n\n" + list)
				}
			}
		}
		return strings.TrimSpace(out.String())
	case "result":
		agreement := strings.LastIndex(content, "\nДоговорённости: ")
		if agreement < 0 {
			return content
		}
		decision := strings.LastIndex(content[:agreement], "\nРешения: ")
		if decision < 0 {
			return content
		}
		var decisions, agreements []any
		if json.Unmarshal([]byte(content[decision+len("\nРешения: "):agreement]), &decisions) != nil || json.Unmarshal([]byte(content[agreement+len("\nДоговорённости: "):]), &agreements) != nil {
			return content
		}
		out := strings.TrimSpace(content[:decision])
		for _, section := range []struct {
			title string
			items []any
		}{{"Решения", decisions}, {"Договорённости", agreements}} {
			list, valid := ragMarkdownList(section.items)
			if !valid {
				return content
			}
			if list != "" {
				out += "\n\n## " + section.title + "\n\n" + list
			}
		}
		return strings.TrimSpace(out)
	}
	return content
}
