package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDynamicChatReadsLargeUnicodeResultPages(t *testing.T) {
	s := testServer(t)
	description := strings.Repeat("Нейтральные тестовые данные. ", 900) + "Конечная контрольная метка."
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic paged task", "description": description}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	decisions, pages := 0, 0
	text := ""
	chatWorkflowStepModel(t, s, func(input M) any {
		if input["pipeline_phase"] == "assessment" {
			if !strings.Contains(text, "Конечная контрольная метка.") {
				t.Error("paged batches did not reconstruct the original source")
			}
			return M{"action": "answer", "answer": "Все страницы прочитаны, конечная метка найдена.", "completion": M{"status": "achieved", "basis": "Complete original source reconstructed and checked"}}
		}
		decisions++
		understanding := M{"goal": "Прочитать полное описание учебной задачи", "scope": []string{"Только чтение текущей задачи"}, "completion_criteria": []string{"Весь исходник восстановлен через страницы, конечная метка проверена"}}
		if decisions == 1 {
			return M{"action": "batch", "understanding": understanding, "calls": []M{{"tool_id": "core.context.refresh", "arguments": M{}}}, "step_complete": false}
		}
		sourceID, offset, last := "", 0.0, M(nil)
		for _, row := range workflowRecords(input["observations"]) {
			if row["tool_id"] == "core.context.refresh" {
				sourceID = str(row, "run_id")
			}
			if row["tool_id"] == "core.execution.result" && row["status"] == "COMPLETED" {
				last = obj(row, "result")
			}
		}
		if !strings.HasPrefix(sourceID, "ref_") {
			t.Error("original run reader is missing")
		}
		if last != nil {
			pages++
			text += str(last, "text")
			if last["next_offset"] == nil {
				return M{"action": "batch", "calls": []M{}, "step_complete": true, "step_result": "Исходник прочитан полностью, конечная метка найдена"}
			}
			if num(last, "next_offset") <= offset {
				t.Fatal("cursor did not advance")
			}
			offset = num(last, "next_offset")
		}
		return M{"action": "batch", "calls": []M{{"tool_id": "core.execution.result", "arguments": M{"run_id": sourceID, "offset": offset}}}, "step_complete": false}
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"context_length": 16384}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай актуальное описание задачи целиком и проверь конечную метку."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 120)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	var source M
	check(json.Unmarshal([]byte(text), &source))
	if !strings.Contains(text, description) {
		t.Error("paged result did not preserve the full original Unicode source")
	}
	if row["status"] != "COMPLETED" || pages < 3 || !strings.Contains(str(row, "answer"), "конечная метка найдена") {
		t.Fatal("result paging did not finish", row["status"], decisions, pages, row["error"])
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
