package server

import (
	"strings"
	"time"
)

// Carry rejected cards across the failed workflow transaction. They are saved
// by the lease owner alongside the failure, never as accepted knowledge.
type documentKnowledgeFailure struct {
	message    string
	diagnostic M
}

func (e *documentKnowledgeFailure) Error() string { return e.message }
func (e *documentKnowledgeFailure) Unwrap() error { return apiError{422, e.message} }

func rejectedKnowledgeDiagnostic(doc, result M, message string) M {
	cards := []M{}
	rejected := 0
	content := str(doc, "content")
	seen := map[string]bool{}
	for index, note := range workflowRecords(result["notes"]) {
		quotes := []M{}
		key := strings.TrimSpace(str(note, "key"))
		invalid := key == "" || seen[key] || strings.TrimSpace(str(note, "title")) == "" || strings.TrimSpace(str(note, "content")) == ""
		seen[key] = true
		for _, quote := range stringsArray(note["evidence"]) {
			matches := strings.TrimSpace(quote) != "" && strings.Contains(content, quote)
			invalid = invalid || !matches
			quotes = append(quotes, M{"quote": bounded(quote, 2000), "matches_source": matches, "truncated": len([]rune(quote)) > 2000})
		}
		if invalid || len(quotes) == 0 {
			rejected++
			if len(cards) < 3 {
				cards = append(cards, M{"number": index + 1, "key": bounded(str(note, "key"), 200), "title": bounded(str(note, "title"), 300), "content": bounded(str(note, "content"), 5000), "evidence": quotes})
			}
		}
	}
	return M{"version": doc["version"], "error": message, "stage": "knowledge_analysis", "cards": cards, "cards_truncated": rejected > len(cards), "captured_at": time.Now().UTC(), "snapshot_available": true}
}

func knowledgeDiagnosticReason(message string) string {
	switch {
	case strings.HasPrefix(message, "Document knowledge quote is not in the source"):
		return "Цитата в предложенной AI карточке не совпадает с текстом исходного документа. Карточка не сохранена в память."
	case message == "Document knowledge evidence reference is invalid":
		return "AI указал неверный источник, версию или диапазон строк доказательства. Подробности приведены по карточкам; результат не сохранён."
	case message == "Document knowledge needs source evidence":
		return "Предложенная AI карточка не содержит цитат-оснований. Карточка не сохранена в память."
	case message == "Invalid document knowledge note":
		return "В предложенных карточках отсутствуют обязательные поля или повторяется идентификатор. Результат не сохранён."
	case message == "Embedding service unavailable":
		return "Не удалось получить эмбеддинги документа. Проверьте состояние источника эмбеддингов; ранее сохранённая память не отменяется."
	case message == "Incomplete document cannot replace automatic memory":
		return "Текст документа извлечён не полностью. Он не может заменить автоматическую память."
	default:
		return "Обработка документа остановилась. Техническая причина приведена ниже; AI-чат может помочь её разобрать."
	}
}

func documentDiagnostic(doc M) M {
	snapshot := obj(obj(doc, "metadata"), "knowledge_diagnostic")
	if snapshot["version"] != doc["version"] || snapshot["error"] != doc["error"] {
		snapshot = M{}
	}
	key := hash(M{"version": doc["version"], "error": doc["error"], "snapshot": pick(snapshot, "version", "error", "stage", "cards", "issues")})
	ignored := obj(obj(doc, "metadata"), "knowledge_diagnostic_ignored")
	out := pick(doc, "id", "title", "version", "source_id", "folder_id", "state", "retry_at", "project_id")
	out["diagnostic_key"], out["ignored"] = key, ignored["key"] == key
	out["reason"], out["technical_error"] = knowledgeDiagnosticReason(str(doc, "error")), bounded(str(doc, "error"), 2000)
	out["snapshot_available"], out["cards"] = boolean(snapshot, "snapshot_available"), workflowRecords(snapshot["cards"])
	out["cards_truncated"] = boolean(snapshot, "cards_truncated")
	out["issues"] = workflowRecords(snapshot["issues"])
	out["source_excerpt"], out["source_truncated"] = bounded(str(doc, "content"), 4000), len([]rune(str(doc, "content"))) > 4000 || boolean(obj(doc, "metadata"), "truncated")
	out["retry_scheduled"] = doc["retry_at"] != nil
	out["resolved"] = doc["state"] != "FAILED"
	if doc["state"] != "FAILED" {
		out["reason"] = "Документ больше не находится в состоянии ошибки. Проверьте текущий статус обработки."
	}
	if !boolean(snapshot, "snapshot_available") {
		out["limitation"] = "Неудачная карточка для этой попытки не сохранена. Известны только причина отказа и текущий исходный текст."
	}
	return out
}

func (q *request) requireDocumentDiagnostic(doc M, version, key string) M {
	if doc["state"] != "FAILED" || doc["version"] != version {
		fail(409, "Документ или состояние диагностики изменились. Обновите диагностику.")
	}
	diagnostic := documentDiagnostic(doc)
	if str(diagnostic, "diagnostic_key") != key {
		fail(409, "Замечание изменилось. Обновите диагностику.")
	}
	return diagnostic
}
