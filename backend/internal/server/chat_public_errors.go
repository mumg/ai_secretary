package server

import "strings"

// Older artifact executors stored their internal failure (including complete
// tool results) as an answer. Keep that evidence intact, but never send the
// failure envelope to the normal chat view, including on history reconnect.
// Recognize only executor-owned prefixes: user messages and requested JSON
// answers must not be redacted based on their contents.
func (q *request) chatPublicFailureText(text string) string {
	paused := strings.HasPrefix(text, "Выполнение приостановлено:") || strings.HasPrefix(text, "Execution paused:") || strings.HasPrefix(text, "执行已暂停：")
	if paused && (strings.Contains(text, "observations") || strings.Contains(text, "proposed_decision") || strings.Contains(text, "truncated=true") || strings.Contains(text, "execution_step_id")) {
		return q.contactText("Выполнение приостановлено: не удалось подтвердить итог по источникам. Найденные материалы и рабочие результаты сохранены.", "Execution paused: the result could not be verified against its sources. Found materials and working results were saved.", "执行已暂停：未能根据来源确认最终结果。已保留找到的资料和工作结果。")
	}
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
