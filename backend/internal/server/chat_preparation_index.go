package server

// Only the model-visible body is omitted. The durable preparation and activity
// retain the full result. These are read-only calls that may be repeated in
// their original scope; a new read must check the returned source revision.
func chatPreparationContextIndex(row M) M {
	result := obj(row, "result")
	control := chatResultControlFacts(result)
	control["source_read"] = pick(result, "id", "revision", "card_key", "object_id", "field", "request_id", "sha256", "offset", "end_offset", "next_offset", "total", "total_chars", "text_complete", "source_truncated", "has_more", "cards_complete")
	for _, key := range []string{"total", "next_offset", "next_page_offset", "offset", "revision"} {
		if value, ok := result[key]; ok {
			control[key] = value
		}
	}
	items := []M{}
	for _, item := range workflowRecords(result["items"]) {
		items = append(items, pick(item, "id", "revision", "kind"))
	}
	if len(items) > 0 {
		control["items"] = items
	}
	control["content_included"] = false
	control["reader_call"] = pick(row, "tool_id", "arguments")
	control["instruction"] = "Тело прежнего чтения скрыто из текущего окна, полный результат сохранён в журнале. source_read подтверждает только выполненное чтение и его диапазон, не содержание скрытых фактов. Для недостающих фактов используй исходный reader_call через prepare_context; проверь ревизию нового результата. Не выдавай этот индекс за полный текст. Для поиска карточек выбери нужный аспект из данных источника, вместо повторного чтения всех аспектов."
	return control
}
