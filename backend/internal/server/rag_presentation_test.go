package server

import (
	"strconv"
	"strings"
	"testing"
)

func TestKnowledgeAnalysisMarkdownPreservesRawAndPagination(t *testing.T) {
	s := testServer(t)
	topics := []M{{"title": "Synthetic platform plan", "current_state": "**Pilot confirmed**.", "decisions": []M{{"text": "Use the existing service.", "event_id": newID()}}, "open_questions": []M{{"text": "Who maintains it?", "event_id": newID()}}, "next_steps": []M{{"text": "Prepare a test report.", "event_id": newID()}}}}
	raw := "Общий итог обсуждения.\n" + string(workflowJSON(topics))
	var doc M
	policyJob(t, s, func(q *request) {
		doc = q.ragPutDocument("thread", newID(), "", "", "Synthetic knowledge", raw, M{"kind": "analysis", "source_kind": "thread", "source_record_id": newID()})
	})
	path := "/api/v1/rag/documents/" + str(doc, "id")
	plain := M(call(t, s, "GET", path, nil, 200).(map[string]any))
	if plain["content"] != raw {
		t.Fatal("raw document API changed")
	}
	readable := M(call(t, s, "GET", path+"?format=markdown", nil, 200).(map[string]any))
	content := str(readable, "content")
	for _, text := range []string{"Общий итог обсуждения.", "## Synthetic platform plan", "**Pilot confirmed**.", "### Решения", "- Use the existing service.", "### Открытые вопросы", "- Who maintains it?", "### Следующие шаги", "- Prepare a test report."} {
		if !strings.Contains(content, text) {
			t.Error("missing readable section", text)
		}
	}
	if strings.Contains(content, `"event_id"`) || strings.Contains(content, `"current_state"`) {
		t.Fatal("raw analysis JSON shown")
	}
	var collected strings.Builder
	for offset := 0; ; {
		page := M(call(t, s, "GET", path+"?format=markdown&limit=17&offset="+strconv.Itoa(offset), nil, 200).(map[string]any))
		collected.WriteString(str(page, "content"))
		if !boolean(page, "has_more") {
			break
		}
		next := int(num(page, "next_offset"))
		if next <= offset {
			t.Fatal("pagination did not advance")
		}
		offset = next
	}
	if collected.String() != content {
		t.Fatal("formatted pages lost or duplicated text")
	}
	policyJob(t, s, func(q *request) {
		if q.one(`SELECT content FROM rag_documents WHERE id=$1`, doc["id"])["content"] != raw {
			t.Error("presentation rewrote stored knowledge")
		}
	})
}

func TestKnowledgeMarkdownMeetingAndOrdinaryDocuments(t *testing.T) {
	raw := "**Synthetic meeting summary**\nРешения: [\"Use the pilot\"]\nДоговорённости: [\"Prepare a report\"]"
	doc := M{"content": raw, "metadata": M{"kind": "analysis", "source_kind": "result"}}
	formatted := ragDocumentMarkdown(doc)
	if !strings.Contains(formatted, "## Решения\n\n- Use the pilot") || !strings.Contains(formatted, "## Договорённости\n\n- Prepare a report") {
		t.Fatal("meeting lists not formatted", formatted)
	}
	for _, content := range []string{"# Plain Markdown\n\n**Example**", `[{"title":"ordinary JSON","current_state":"preserve literal data"}]`, "```json\n{}\n```"} {
		if ragDocumentMarkdown(M{"content": content, "metadata": M{"kind": "document"}}) != content {
			t.Fatal("ordinary document reinterpreted")
		}
	}
	unknown := "Original summary\n" + string(workflowJSON([]M{{"title": "Synthetic topic", "current_state": "Still under discussion", "decisions": []any{M{"unrecognized": "Preserve this material"}}}}))
	if ragDocumentMarkdown(M{"content": unknown, "metadata": M{"kind": "analysis", "source_kind": "thread"}}) != unknown {
		t.Fatal("unknown topic item silently dropped")
	}
	malformed := "Original summary\n[{not valid json}"
	if ragDocumentMarkdown(M{"content": malformed, "metadata": M{"kind": "analysis", "source_kind": "thread"}}) != malformed {
		t.Fatal("malformed source content lost")
	}
}
