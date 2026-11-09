package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDynamicChatReadsLargeUnicodeResultPages(t *testing.T) {
	s := testServer(t)
	description := strings.Repeat("Нейтральные тестовые данные. ", 900) + "Конечная контрольная метка."
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic paged task", "description": description}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	programs, pages := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "program_verified") {
			output := obj(obj(input, "program_result"), "model_output")
			pages = int(num(output, "pages"))
			if !boolean(output, "found") {
				t.Error("paged program did not reconstruct the original source")
			}
			return M{"action": "answer", "answer": "Все страницы прочитаны, конечная метка найдена.", "completion": M{"status": "achieved", "basis": "Complete original source reconstructed and checked"}}
		}
		programs++
		p := syntheticChatProgram()
		p["understanding"] = M{"goal": "Прочитать полное описание учебной задачи", "scope": []string{"Только чтение текущей задачи"}, "completion_criteria": []string{"Весь исходник восстановлен через страницы, конечная метка проверена"}}
		if programs == 1 {
			p["program"] = `const source=await tools.call("core.context.refresh",{});return {model_output:{fetched:true}};`
			p["declarations"] = []M{{"step_id": "fetch", "tool_id": "core.context.refresh", "side_effects": false, "expected_result": "Original source stored", "max_calls": 1, "require_review": false}}
			p["assertions"] = []string{"source !== null"}
			p["step_complete"] = false
			return p
		}
		sourceID := ""
		for _, row := range workflowRecords(input["observations"]) {
			if row["tool_id"] == "core.context.refresh" {
				sourceID = str(row, "run_id")
			}
		}
		if !validUUID(sourceID) {
			t.Error("original run reader is missing")
		}
		p["program"] = fmt.Sprintf(`let offset=0,text="",pages=0;while(true){const page=await tools.call("core.execution.result",{run_id:%q,offset});text+=page.text;pages++;if(page.next_offset===null)break;assert(page.next_offset>offset,"cursor must advance");offset=page.next_offset;}const source=JSON.parse(text);return {text,model_output:{pages,found:text.includes("Конечная контрольная метка.")}};`, sourceID)
		p["declarations"] = []M{{"step_id": "page", "tool_id": "core.execution.result", "side_effects": false, "expected_result": "Original Unicode pages", "max_calls": 20, "require_review": false}}
		p["call_budget"] = 20
		p["assertions"] = []string{`pages>=3 && text.includes("Конечная контрольная метка.")`}
		return p
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"context_length": 16384}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай актуальное описание задачи целиком и проверь конечную метку."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 120)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	policyJob(t, s, func(q *request) {
		saved := q.rows(`SELECT value#>>'{result,text}' AS text FROM chat_context_items WHERE session_id=$1 AND value#>'{result,model_output,pages}' IS NOT NULL`, turn["session_id"])
		if len(saved) != 1 || !json.Valid([]byte(str(saved[0], "text"))) || !strings.Contains(str(saved[0], "text"), description) {
			t.Error("paged result did not preserve the full original Unicode source")
		}
	})
	if row["status"] != "COMPLETED" || programs != 2 || pages < 3 || !strings.Contains(str(row, "answer"), "конечная метка найдена") {
		t.Fatal("result paging did not finish", row["status"], programs, pages, row["error"])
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
