package server

import "strings"

// Older artifact executors stored their internal failure (including complete
// tool results) as an answer. Keep that evidence intact, but never send the
// failure envelope to the normal chat view, including on history reconnect.
// Recognize only executor-owned prefixes: user messages and requested JSON
// answers must not be redacted based on their contents.
func (q *request) chatPublicFailureText(text string) string {
	for _, prefix := range []string{
		"Не удалось завершить подготовку результата:",
		"The result could not be completed:",
		"未能完成结果：",
	} {
		if strings.HasPrefix(text, prefix) {
			return q.contactText("Не удалось завершить подготовку результата.", "The result could not be completed.", "未能完成结果。")
		}
	}
	return text
}

func (q *request) chatPublicFailureFields(row M) {
	for _, key := range []string{"answer", "error", "partial_answer", "message"} {
		if text, ok := row[key].(string); ok {
			row[key] = q.chatPublicFailureText(text)
		}
	}
}
