package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDynamicChatReadsLargeUnicodeResultPages(t *testing.T) {
	s := testServer(t)
	description := strings.Repeat("Нейтральные тестовые данные. ", 900) + "Конечная контрольная метка."
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic paged task", "description": description}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	var sourceID, text string
	pages, offset := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
		}
		if len(observations) == 1 {
			sourceID = str(observations[0], "run_id")
			if obj(observations[0], "result")["stored_result_run_id"] != sourceID {
				t.Error("large result is not available by its original run")
			}
		} else {
			page := observations[len(observations)-1]
			result := obj(page, "result")
			if page["tool_id"] != "core.execution.result" || str(result, "text") == "" || result["stored_result_run_id"] != nil || !utf8.ValidString(str(result, "text")) {
				t.Error("bounded Unicode page was hidden behind another pointer")
				return M{"action": "answer", "answer": "Page missing"}
			}
			if obj(page, "arguments")["run_id"] != sourceID || int(num(obj(page, "arguments"), "offset")) != offset {
				t.Error("page lost its source or cursor")
			}
			pages++
			text += str(result, "text")
			if result["next_offset"] == nil {
				var actual M
				if err := json.Unmarshal([]byte(text), &actual); err != nil || !strings.Contains(text, description) {
					t.Error("paged result did not reconstruct the original context", err)
				}
				return M{"action": "answer", "answer": "Все страницы прочитаны, конечная метка найдена."}
			}
			offset = int(num(result, "next_offset"))
		}
		return M{"action": "call", "tool_id": "core.execution.result", "arguments": M{"run_id": sourceID, "offset": offset}}
	})
	// A result is replaced by its reader only above a quarter of the window.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"context_length": 16384}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай актуальное описание задачи целиком и проверь конечную метку."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 50)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || pages < 3 || !strings.Contains(str(row, "answer"), "конечная метка найдена") {
		t.Fatal("result paging did not finish", row["status"], pages, row["error"])
	}
}

func TestDynamicChatOldPageRetainsOriginalCursor(t *testing.T) {
	args := M{"run_id": newID(), "offset": 8000, "limit": 8000}
	rows := []M{{"run_id": newID(), "tool_id": "core.execution.result", "arguments": args, "result": M{"text": strings.Repeat("Я", 8000), "total": 24000, "next_offset": 16000}}}
	for i := 0; i < 41; i++ {
		rows = append(rows, M{"tool_id": "core.context.refresh", "run_id": newID(), "result": M{}})
	}
	actual := chatModelObservations(rows)[0]
	result := obj(actual, "result")
	if num(obj(actual, "arguments"), "offset") != 8000 || num(result, "next_offset") != 16000 || num(result, "total") != 24000 || result["text"] != nil || result["stored_result_run_id"] != nil {
		t.Fatal("old page lost its original cursor or repeated its body", actual)
	}
	if str(obj(rows[0], "result"), "text") == "" {
		t.Fatal("presentation compaction mutated the stored result")
	}
}

func TestDynamicChatOwnerIdentityGroundsOnlyConfiguredAddresses(t *testing.T) {
	original := M{"query": "Учти меня", "user_identity": M{"names": []string{"Вымышленный Владелец"}, "addresses": []string{"owner@example.test"}}}
	if !toolEmailGrounded("owner@example.test", original, nil) || toolEmailGrounded("invented@example.test", original, nil) {
		t.Fatal("owner identity is ignored or authorizes unrelated addresses")
	}
}
