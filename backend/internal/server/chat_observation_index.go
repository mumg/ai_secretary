package server

// Collapse identical bodies, never execution records. This is lossless even
// before a remote server has advertised its window: the latest identical body
// stays visible, and each original run remains separately addressable.
func chatDeduplicateObservationBodies(rows []M) {
	seen := map[string]string{}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row["status"] != "COMPLETED" || !validUUID(str(row, "run_id")) {
			continue
		}
		key := hash(pick(row, "tool_id", "arguments", "result"))
		if latest := seen[key]; latest != "" {
			if latest == row["run_id"] {
				continue
			}
			index := chatResultControlFacts(obj(row, "result"))
			index["same_result_as"] = M{"run_id": latest}
			index["reader_call"] = M{"tool_id": "core.execution.result", "arguments": M{"run_id": row["run_id"]}}
			index["instruction"] = "Тело идентично видимому результату same_result_as; запись этого исполнения и его собственный run_id сохранены. Это ссылка на те же данные, а не новое выполнение. Если тело больше не видно в окне, используй reader_call; не повторяй предметное действие."
			if len(workflowJSON(index)) < len(workflowJSON(row["result"])) && llmTokenSize(index) < llmTokenSize(row["result"]) {
				row["result"], row["context_compacted"] = index, true
			}
		} else {
			seen[key] = str(row, "run_id")
		}
	}
}
