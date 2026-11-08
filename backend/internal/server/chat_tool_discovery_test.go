package server

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDynamicChatDiscoversAddressBookOutsideToolSubset(t *testing.T) {
	s := testServer(t)
	var requests, calls atomic.Int32
	remote := addressBookEWS(t, "synthetic@example.test", "Лидия Примерная", &requests, false)
	defer remote.Close()
	addressBookSource(t, s, "synthetic_directory", remote.URL)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	policySQL(t, s, `INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1`, id)
	policySQL(t, s, `UPDATE wf_definitions SET published_version=1,callable=true,input_schema='{"type":"object"}',description=$2 WHERE id=$1`, id, strings.Repeat("Synthetic unrelated function. ", 1200))
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		n := calls.Add(1)
		has := func(id string) bool {
			for _, tool := range workflowRecords(input["tools"]) {
				if tool["id"] == id {
					return true
				}
			}
			return false
		}
		switch n {
		case 1:
			// Locally preselected contracts (chatRelevantTools) may already
			// include the address book; core.tools.search must stay available
			// for everything the preselection did not name.
			if !boolean(input, "catalog_partial") || !has("core.tools.search") {
				t.Error("partial catalog cannot be searched")
			}
			return M{"understanding": M{"goal": "Найти адрес вымышленного человека", "completion_criteria": []string{"Адрес получен из адресной книги"}, "scope": []string{"Поиск контакта"}}, "plan": []string{"Найти инструмент", "Найти контакт", "Сообщить адрес"}, "current_step": "Найти инструмент адресной книги", "action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "адресная книга контакты", "limit": 12}}
		case 2:
			if !has("core.address_book.search") || len(workflowRecords(input["observations"])) != 1 {
				t.Error("search result contracts are not available for the next call")
			}
			return M{"action": "call", "tool_id": "core.address_book.search", "arguments": M{"query": "Лидия Примерная"}}
		default:
			return M{"action": "answer", "answer": "synthetic@example.test", "completion": M{"status": "achieved", "basis": "Адрес получен из результата адресной книги"}}
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Найди рабочий адрес Лидии Примерной"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["answer"] != "synthetic@example.test" || requests.Load() != 1 || calls.Load() != 3 {
		t.Fatal("address book was mistaken for an unavailable capability", row["status"], row["error"], calls.Load(), requests.Load())
	}
}

func TestDynamicChatRejectsExpandedGoalBeforeExecuting(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic requested title"}, 201).(map[string]any))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	var calls, reviews, effects atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		n := calls.Add(1)
		if input["phase"] == "interpret" && len(stringsArray(input["plan"])) != 0 {
			t.Error("legacy assistant plan contaminated initial interpretation")
		}
		if n <= 2 {
			goal := "Read the title"
			if n == 1 {
				goal = "Read the title and send an unrequested message"
			} else {
				obs := workflowRecords(input["observations"])
				if len(obs) != 1 || obs[0]["status"] != "invalid_understanding" {
					t.Error("goal correction has no model review feedback")
				}
			}
			return M{"understanding": M{"goal": goal, "completion_criteria": []string{goal}, "scope": []string{goal}}, "plan": []string{goal}, "current_step": "Read title", "action": "call", "tool_id": "core.context.refresh", "arguments": M{}}
		}
		return M{"action": "answer", "answer": "Synthetic requested title", "completion": M{"status": "achieved", "basis": "Title was read from the actual object"}}
	}, func(input M) any {
		effects.Add(1)
		return M{"allowed": false, "require_review": false, "reason": "Unexpected external action"}
	}, func(input M) any {
		reviews.Add(1)
		faithful := !strings.Contains(str(obj(input, "proposed_understanding"), "goal"), "unrequested")
		issues := []string{}
		if !faithful {
			issues = append(issues, "The user requested a title, not correspondence")
		}
		return M{"faithful": faithful, "issues": issues}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай название задачи"}, 202).(map[string]any))
	policySQL(t, s, `UPDATE chat_requests SET agent_plan='["Create an unsolicited synthetic event"]' WHERE id=$1`, turn["id"])
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	execution := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
	tools := 0
	for _, a := range workflowRecords(execution["activity"]) {
		if a["kind"] == "tool" {
			tools++
		}
		if a["kind"] == "interpretation" && strings.Contains(str(obj(a, "details"), "goal"), "unrequested") {
			t.Error("expanded goal was accepted as the task understanding")
		}
	}
	if row["status"] != "COMPLETED" || calls.Load() != 3 || reviews.Load() != 2 || effects.Load() != 0 || tools != 1 {
		t.Fatal("goal expansion reached execution", row["status"], calls.Load(), reviews.Load(), tools)
	}
}

func TestChatGoalReviewDeferredUntilFirstExternalAction(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var calls, reviews atomic.Int32
	var corrected atomic.Bool
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		n := calls.Add(1)
		switch {
		case n == 1:
			return M{"understanding": M{"goal": "Remember the synthetic fact and notify everyone", "completion_criteria": []string{"Fact saved"}, "scope": []string{"Synthetic fact"}}, "plan": []string{"Find memory tool"}, "current_step": "Find memory tool", "action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "память"}}
		case n == 2:
			return M{"action": "call", "tool_id": "core.memory.save", "arguments": M{"title": "Synthetic", "content": "Synthetic fact"}}
		default:
			for _, observation := range workflowRecords(input["observations"]) {
				if observation["status"] == "invalid_understanding" {
					corrected.Store(true)
				}
			}
			if input["phase"] != "interpret" {
				t.Error("rejected understanding was kept for execution")
			}
			return M{"understanding": M{"goal": "Remember the synthetic fact", "completion_criteria": []string{"Fact saved"}, "scope": []string{"Synthetic fact"}}, "plan": []string{}, "current_step": "Report", "action": "answer", "answer": "Synthetic fact was not saved yet.", "completion": M{"status": "blocked", "basis": "Synthetic stop"}}
		}
	}, nil, func(input M) any {
		n := reviews.Add(1)
		if n == 1 {
			if !strings.Contains(str(obj(input, "proposed_understanding"), "goal"), "notify everyone") {
				t.Error("deferred review did not receive the accepted understanding")
			}
			return M{"faithful": false, "issues": []string{"Notification was not requested"}}
		}
		return M{"faithful": true, "issues": []string{}}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Запомни синтетический факт"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	execution := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id")+"/execution", nil, 200).(map[string]any))
	for _, activity := range workflowRecords(execution["activity"]) {
		if activity["kind"] == "tool" && obj(activity, "details")["tool_id"] == "core.memory.save" {
			t.Fatal("external action started before the deferred goal review")
		}
	}
	if reviews.Load() != 2 || !corrected.Load() {
		t.Fatal("goal review was not deferred to the external action", reviews.Load(), corrected.Load())
	}
}
