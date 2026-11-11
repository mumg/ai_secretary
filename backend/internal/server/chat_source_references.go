package server

import "strings"

const chatContextSourceIDDescription = "Только items[].source_id из core.chat_context.search. Это не file_id вложения, не run_id результата инструмента, не id рабочего объекта и не id поискового фрагмента. Для файла используй его read_tools с file_id; для запуска — core.execution.result с run_id; для рабочего объекта — core.chat_context.read с id и revision."

func (q *request) chatContextSourceReferenceProblem(original, args M) string {
	current := q.one("SELECT id,session_id,created_at FROM chat_requests WHERE id=$1", original["id"])
	if len(q.rows(`SELECT s.id`+chatContextScopedSources+` AND s.id::text=$4`, current["session_id"], current["created_at"], current["id"], str(args, "source_id"))) == 1 {
		return ""
	}
	return q.chatContextSourceRecovery(current, args)
}

// Diagnose only identifiers owned by this chat. A foreign or absent ID gets
// the same search guidance, without revealing whether it exists elsewhere.
func (q *request) chatContextSourceRecovery(current, args M) string {
	id := str(args, "source_id")
	base := "source_id должен быть ID источника из core.chat_context.search, а не другим UUID. "
	if validUUID(id) {
		files := q.rows(`SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL`, current["session_id"], id)
		if len(files) > 0 {
			readers := stringsArray(q.chatFileMetadata(files[0])["read_tools"])
			hint := "Используй профильный инструмент чтения вложения с file_id."
			if len(readers) > 0 {
				hint = "Доступные читатели файла: " + strings.Join(readers, ", ") + "; аргументы " + string(workflowJSON(M{"file_id": id})) + ". Если контракта нет в tools, найди точный ID читателя через core.tools.search."
			}
			return base + "Передан file_id файла текущего чата. " + hint
		}
		if len(q.wfRows(`SELECT w.id FROM wf_runs w JOIN chat_requests r ON r.id::text=w.object_id WHERE w.id=$1 AND w.object_type='chat' AND r.session_id=$2 AND (r.created_at,r.id)<=($3::timestamptz,$4::uuid)`, id, current["session_id"], current["created_at"], current["id"])) > 0 {
			return base + "Передан run_id запуска инструмента. Читай его результат через core.execution.result с arguments=" + string(workflowJSON(M{"run_id": id, "limit": 16000})) + "; продолжай по next_offset. Повтор read_source с этим ID не получит результат запуска."
		}
		items := q.rows(`SELECT id,revision FROM chat_context_items WHERE session_id=$1 AND id=$2`, current["session_id"], id)
		if len(items) > 0 {
			return base + "Передан id рабочего объекта. Используй core.chat_context.read с arguments=" + string(workflowJSON(M{"id": id, "revision": items[0]["revision"]})) + ", выбрав нужную часть через path."
		}
	}
	return "Источник текущего чата не найден. " + base + "Выполни core.chat_context.search с query и возьми source_id из найденного элемента; прежний ID повторно не передавай."
}
