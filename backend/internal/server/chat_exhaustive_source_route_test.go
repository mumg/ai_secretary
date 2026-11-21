package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestChatExhaustiveSourceIntentCannotUseSnippetOnlyAnswer(t *testing.T) {
	for _, full := range []bool{true, false} {
		t.Run(map[bool]string{true: "complete_inventory", false: "point_fact"}[full], func(t *testing.T) {
			s := testServer(t)
			query := "Какая версия хранилища указана для учебного сервиса?"
			if full {
				query = "Подготовь для руководителя полный список технологий и версий по всем сервисам учебного продукта."
			}
			turn := chatContextFixture(t, s, "", query, false)
			chatWorkflowModel(t, s, func(input M) any {
				if !boolean(input, "classification_only") {
					t.Error("intent routing invoked archive answer generation")
				}
				return M{"category": "search", "requires_complete_sources": full}
			})
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": turn["id"]}
				result := q.chatManageWorkflow(turn, func(chatUpdate) {})
				if full && !boolean(result, "tool_agent") {
					t.Fatal("complete source inventory was routed to snippet-only answering")
				}
				if !full && result != nil {
					t.Fatal("point fact unnecessarily entered the full execution pipeline")
				}
			})
		})
	}
}

func TestChatSelectedSkillRouteKeepsCompleteSourceScope(t *testing.T) {
	chatSkillRouteScopeFixture(t, false)
}

func TestChatAutomaticSkillRouteKeepsCompleteSourceScope(t *testing.T) {
	chatSkillRouteScopeFixture(t, true)
}

func chatSkillRouteScopeFixture(t *testing.T, automatic bool) {
	t.Helper()
	s := testServer(t)
	const skillID = "inventory-method"
	const query = "Дай полный список технологий и версий по всем учебным сервисам."
	const answer = "Первый сервис — хранилище 3.2. Второй сервис — очередь, версия неизвестна."
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown(skillID)}), "", 201)
	parent := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Учебный продукт"}, 201).(map[string]any))
	child := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Подчинённый сервис", "parent_id": parent["id"]}, 201).(map[string]any))
	foreign := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Другой продукт"}, 201).(map[string]any))
	memoryFixture(t, s, "Стек первого сервиса", "Учебный стек: хранилище 3.2", "ACTIVE", parent["id"], nil)
	memoryFixture(t, s, "Стек второго сервиса", "Учебный стек: очередь, версия неизвестна", "ACTIVE", child["id"], nil)
	memoryFixture(t, s, "Стек чужого сервиса", "Учебный стек: чужое хранилище 9.9", "ACTIVE", foreign["id"], nil)
	sessionInput := M{"tag_ids": []string{str(parent, "id")}}
	if automatic {
		policyJob(t, s, func(q *request) {
			q.exec("UPDATE installed_skills SET metadata=$2 WHERE id=$1", skillID, workflowJSON(syntheticContextSkill()["metadata"]))
			q.insert("communication_sources", M{"id": "synthetic-skill-source", "source_type": "plugin", "label": "Synthetic source"})
			event := q.insert("communication_events", M{"source_id": "synthetic-skill-source", "source_type": "plugin", "external_id": "TEAM-42", "event_type": "task", "direction": "INCOMING", "body": "Synthetic source", "occurred_at": time.Now(), "content_hash": "synthetic-method-event", "source_url": "https://jira.example.test/browse/TEAM-42"})
			task := q.createTask(M{"title": "Учебная задача", "description": "Work type: Architecture", "manually_created": true})
			q.exec("UPDATE tasks SET source_event_id=$2 WHERE id=$1", task["id"], event["id"])
			sessionInput["context_type"], sessionInput["context_id"] = "task", task["id"]
		})
	}
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", sessionInput, 201).(map[string]any))
	if !automatic {
		call(t, s, "PUT", "/api/v1/chat/sessions/"+str(session, "id")+"/skills/"+skillID, M{"active": true}, 200)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if json.NewDecoder(r.Body).Decode(&payload) != nil {
			http.Error(w, "invalid model request", http.StatusBadRequest)
			return
		}
		var input, receipt M
		for _, message := range workflowRecords(payload["messages"]) {
			switch message["role"] {
			case "user":
				check(json.Unmarshal([]byte(str(message, "content")), &input))
			case "tool":
				check(json.Unmarshal([]byte(str(message, "content")), &receipt))
			}
		}
		scope := obj(input, "search_scope")
		if str(input, "user_request") != query || boolean(scope, "all_projects") ||
			len(stringsArray(scope["selected_project_ids"])) != 1 || len(stringsArray(scope["project_ids"])) != 2 ||
			!slices.ContainsFunc(workflowRecords(input["active_skills"]), func(skill M) bool { return skill["id"] == skillID }) {
			t.Error("native chat lost the exhaustive request, the space hierarchy or its active skill", scope, input["active_skills"])
		}
		delta, finish := M{"content": answer}, "stop"
		if receipt == nil {
			delta = M{"tool_calls": []M{{"index": 0, "id": "discover_inventory_search", "type": "function", "function": M{
				"name": chatToolWireName(chatToolSearchID), "arguments": `{"query":"memory.search"}`,
			}}}}
			finish = "tool_calls"
		} else if items := workflowRecords(obj(receipt, "result")["items"]); len(items) == 1 && items[0]["id"] == "core.memory.search" {
			delta = M{"tool_calls": []M{{"index": 0, "id": "inventory_search", "type": "function", "function": M{
				"name": chatToolWireName("core.memory.search"), "arguments": `{"query":"учебный стек"}`,
			}}}}
			finish = "tool_calls"
		} else {
			titles := []string{}
			for _, item := range workflowRecords(obj(receipt, "result")["items"]) {
				titles = append(titles, str(item, "title"))
			}
			slices.Sort(titles)
			if receipt["status"] != "COMPLETED" || !slices.Equal(titles, []string{"Стек второго сервиса", "Стек первого сервиса"}) {
				t.Error("the source search did not return exactly both in-scope services", receipt)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": delta, "finish_reason": finish}}}))
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{
		"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-native-tools", "context_length": 131072,
	}}}, 200)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any))
	if !s.processChat(t.Context()) {
		t.Fatal("chat request was not admitted")
	}
	pumpToolWorkflow(t, s, 16)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" || result["answer"] != answer {
		t.Fatal("native chat did not complete the source inventory", result["status"], result["error"], result["answer"])
	}
}
