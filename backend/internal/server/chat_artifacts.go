package server

import (
	"regexp"
	"sort"
	"strings"
)

const chatArtifactKind = "chat_program_artifact"

var chatStepIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

func chatContextArtifactOverview(value M) M {
	keys := []string{}
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fields := []M{}
	for _, key := range keys {
		if len(fields) >= 20 {
			break
		}
		fields = append(fields, M{"path": "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1"), "bytes": len(workflowJSON(value[key]))})
	}
	if str(value, "kind") != chatArtifactKind {
		// Keep all structural paths, including collections, alongside page
		// titles/counts. Bodies remain behind explicit readers.
		overview := chatContextOverview(value)
		overview["fields"] = fields
		pages := workflowRecords(overview["pages"])
		for _, page := range pages {
			delete(page, "excerpt")
		}
		overview["pages"] = pages
		overview["bytes"], overview["field_count"] = len(workflowJSON(value)), len(keys)
		return overview
	}
	return M{"fields": fields, "bytes": len(workflowJSON(value)), "field_count": len(keys)}
}

// The workflow journal remains the execution evidence; working memory is the
// addressable data plane shared by successive scripts. IDs are stable across
// collection/replay and SQL scope checks prevent access from another session.
func (q *request) chatStoreArtifact(original M, id, title string, value M) M {
	session := q.previewSession(original)
	if !validUUID(id) {
		id = newID()
	}
	if len(workflowJSON(value)) > 32<<20 {
		fail(413, "Артефакт превышает 32 МиБ; разделите данные")
	}
	// Serialize quota writers without blocking foreign-key KEY SHARE locks.
	// chatSaveTaskUnderstanding publishes on another connection before this
	// transaction commits; FOR UPDATE would make it wait on its own executor.
	q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR NO KEY UPDATE", session)
	if num(q.one("SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1", session), "n") >= 1000 && len(q.rows("SELECT id FROM chat_context_items WHERE id=$1 AND session_id=$2", id, session)) == 0 {
		fail(422, "В сессии уже 1000 рабочих записей")
	}
	q.exec(`INSERT INTO chat_context_items(id,session_id,title,summary,value) VALUES($1,$2,$3,$4,$5) ON CONFLICT(id) DO NOTHING`, id, session, bounded(title, 200), "Результат выполнения поручения; полные данные доступны через core.chat_context.read", workflowJSON(value))
	row := q.chatContextRecord(id, session, false)
	ref := pick(row, "id", "revision", "title")
	ref["reader"] = M{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": row["revision"], "full": true}}
	return ref
}

func (q *request) chatStoreObservation(original, observation M) {
	result := obj(observation, "result")
	if result["score"] != nil && num(result, "slide_revision") > 0 && num(result, "slide_number") > 0 {
		if advice := q.chatSlideRepairAdvice(str(original, "id"), str(observation, "tool_id"), result); advice != "" {
			observation["repair_guidance"] = advice
		}
	}
	q.historyEvent(original["id"], "tool.result", observation)
	if !validUUID(str(observation, "run_id")) || len(obj(observation, "artifact")) > 0 {
		return
	}
	observation["artifact"] = q.chatStoreArtifact(original, str(observation, "run_id"), "Результат: "+str(observation, "tool_id"), M{
		"kind": chatArtifactKind, "tool_id": observation["tool_id"], "status": observation["status"],
		"arguments": observation["arguments"], "result": observation["result"],
	})
}

func chatCatalogTool(catalog []M, id string) M {
	for _, t := range catalog {
		if str(t, "id") == id {
			return t
		}
	}
	return nil
}

// Results of completed plan steps have stable references by step ID.
func chatStepArtifacts(agent M) M {
	refs := workflowClone(obj(agent, "step_artifacts"))
	if refs == nil {
		refs = M{}
	}
	return refs
}
