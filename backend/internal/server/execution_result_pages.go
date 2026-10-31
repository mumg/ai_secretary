package server

import "strings"

func executionResultPage(value, args M) M {
	text := string(workflowJSON(value))
	if plain, ok := value["text"].(string); ok {
		text = plain
	}
	chars := []rune(text)
	offset, limit := int(num(args, "offset")), int(num(args, "limit"))
	if offset < 0 {
		offset = 0
	}
	if offset > len(chars) {
		offset = len(chars)
	}
	if limit == 0 {
		limit = 8000
	}
	if limit < 100 {
		limit = 100
	}
	if limit > 16000 {
		limit = 16000
	}
	query := strings.TrimSpace(str(args, "query"))
	matched := true
	if query != "" {
		// Byte indexes cannot be used as Unicode page cursors.
		remainder := string(chars[offset:])
		lower := strings.ToLower(remainder)
		index := strings.Index(lower, strings.ToLower(query))
		if index < 0 {
			offset = len(chars)
			matched = false
		} else {
			offset += len([]rune(lower[:index]))
			before := min(200, limit/4)
			limit = max(limit, len([]rune(query))+before)
			if offset > before {
				offset -= before
			} else {
				offset = 0
			}
		}
	}
	end := offset + limit
	if end > len(chars) {
		end = len(chars)
	}
	result := M{"run_id": args["run_id"], "text": string(chars[offset:end]), "offset": offset, "total": len(chars), "next_offset": nil, "source_truncated": boolean(value, "truncated")}
	if end < len(chars) {
		result["next_offset"] = end
	}
	if query != "" {
		result["query"] = query
		result["match_found"] = matched
	}
	if result["next_offset"] == nil {
		result["instruction"] = "Чтение завершено. Используй полученные данные для ответа; повторное чтение результата не требуется."
	} else {
		result["instruction"] = "Страница уже содержит текст. Для поиска нужного факта передай query с тем же исходным run_id; следующая страница — next_offset. Не читай run_id этого вызова."
	}
	return result
}
