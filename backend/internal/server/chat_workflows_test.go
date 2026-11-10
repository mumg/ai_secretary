package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func chatWorkflowModel(t *testing.T, s *Server, respond func(M) any, policies ...func(M) any) {
	t.Helper()
	legacy := &chatLegacyAdapter{server: s}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-chat-manager"}}})
			return
		}
		var body, input M
		check(json.NewDecoder(r.Body).Decode(&body))
		if body["stream"] != true {
			t.Error("chat workflow model must use streaming transport")
		}
		messages := workflowRecords(body["messages"])
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		var answer any
		if boolean(input, "skill_selection") {
			answer = M{"skill_ids": []string{}}
			if len(policies) > 5 && policies[5] != nil {
				answer = policies[5](input)
			}
		} else if boolean(input, "batch_achievement_review") {
			if len(policies) > 4 && policies[4] != nil {
				answer = policies[4](input)
			} else {
				checks := []M{}
				for _, achievement := range workflowRecords(input["achievements_to_verify"]) {
					checks = append(checks, M{"achievement_id": achievement["achievement_id"], "status": "met", "evidence": "Synthetic expected result is available"})
				}
				answer = M{"checks": checks}
			}
		} else if boolean(input, "delivery_checkpoint") && len(policies) > 3 && policies[3] != nil {
			answer = policies[3](input)
		} else if boolean(input, "delivery_checkpoint") {
			answer = M{"complete": false, "answer": "", "basis": "", "remaining": "Continue the controlled fixture"}
		} else if boolean(input, "completion_review") && len(policies) > 2 && policies[2] != nil {
			answer = policies[2](input)
		} else if boolean(input, "completion_review") {
			answer = M{"valid": true, "issues": []string{}}
		} else if boolean(input, "goal_review") && len(policies) > 1 && policies[1] != nil {
			answer = chatSyntheticPermissions(input, policies[1](input))
		} else if boolean(input, "goal_review") {
			answer = chatSyntheticPermissions(input, M{"faithful": true, "issues": []string{}})
		} else {
			answer = legacy.respond(input, respond)
		}
		// Existing workflow fixtures focus on execution rather than interpretation.
		// Supply generic model output for the new fields unless a test provides its
		// own interpretation (the intent tests always provide explicit values).
		if decision, ok := answer.(M); ok && decision["action"] != "prepare_skills" && decision["action"] != "plan" && (input["phase"] == "interpret" || input["phase"] == "revise" || input["phase"] == "execute") {
			if input["phase"] != "execute" {
				if decision["understanding"] == nil {
					decision["understanding"] = M{"goal": input["user_request"], "completion_criteria": []string{"Return the synthetic requested result"}, "scope": []string{"Only the synthetic user request"}}
				}
				if decision["plan"] == nil {
					decision["plan"] = []string{}
				}
				if decision["current_step"] == nil {
					decision["current_step"] = "Execute the selected synthetic action"
				}
			}
			if decision["action"] == "answer" && decision["completion"] == nil {
				decision["completion"] = M{"status": "achieved", "basis": "Synthetic result available"}
			}
		}
		content, ok := answer.(string)
		if !ok {
			content = string(workflowJSON(answer))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		runes := []rune(content)
		for _, part := range []string{string(runes[:len(runes)/2]), string(runes[len(runes)/2:])} {
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": part}}}}))
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-chat-manager", "context_length": 131072}}}, 200)
}

func chatWorkflowTurn(t *testing.T, s *Server, session M, text string) M {
	t.Helper()
	turn := call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any)
	if !s.processChat(context.Background()) {
		t.Fatal("main chat request was not processed")
	}
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" {
		t.Fatal("main chat did not finish", result["status"], result["error"])
	}
	return result
}

func TestChatWorkflowCreateActivateAndReplay(t *testing.T) {
	s := testServer(t)
	plan := M{"operation": "create", "workflow_id": "", "name": "Synthetic result processing", "request": "Create a separate synthetic meeting-result process", "questions": []string{}}
	graph := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	graph.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	graph.Nodes[1].Parameters = M{"values": M{"context.synthetic_processed": true}}
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		calls++
		if input["candidates"] != nil {
			t.Error("workflow command reached archive selection")
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			for _, item := range workflowRecords(input["workflow_inventory"]) {
				if item["id"] == "builtin.optional_mr" {
					t.Error("hidden legacy process leaked into the editable inventory")
				}
			}
			if input["records"] != nil || input["candidates"] != nil || len(workflowRecords(input["workflow_inventory"])) == 0 {
				t.Error("intent planning must have inventory and no archive content")
			}
			return plan
		}
		if input["graph"] == nil || input["chat_auto_apply"] != true {
			t.Error("chat did not use the shared graph editor")
		}
		return M{"summary": "Подготовлена обработка результатов", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "Create a separate process for synthetic meeting results")
	var created M
	policyJob(t, s, func(q *request) {
		created = q.wfOne(`SELECT * FROM wf_definitions WHERE NOT builtin`)
		if created["name"] != plan["name"] || !boolean(created, "enabled") || num(created, "published_version") != 1 {
			t.Error("new process was not saved and activated")
		}
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE definition_id=$1`, created["id"]), "n") != 0 {
			t.Error("activating a process must not run it on historic objects")
		}
	})
	if !strings.Contains(str(turn, "answer"), "создан, сохранён и включён") || calls != 2 {
		t.Fatal("chat claimed success incorrectly", turn["answer"], calls)
	}
	policyJob(t, s, func(q *request) {
		q.workflowRun = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='chat' AND object_id=$1`, turn["id"])
		reply := q.archiveAnswer(q.get("chat_requests", turn["id"]), nil)
		if reply["answer"] != turn["answer"] || calls != 2 {
			t.Error("replay must use its committed receipt without another LLM call")
		}
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 1 {
			t.Error("replay duplicated the process")
		}
	})
}

func TestChatWorkflowFindsUnnamedProcessAndPreservesStages(t *testing.T) {
	s := testServer(t)
	original := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	original.Nodes[0].Parameters = M{"object_type": "meeting_result", "action": M{"id": "synthetic_existing", "label": "Synthetic existing action", "checks": []M{}}}
	original.Nodes[1].Parameters = M{"values": M{"context.keep": true}}
	id := workflowPublishObjectTest(t, s, original)
	plan := M{"operation": "update", "workflow_id": id, "name": "", "request": "Add a synthetic marker after processing meeting results", "questions": []string{}}
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		if input["candidates"] != nil {
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			found := false
			for _, item := range workflowRecords(input["workflow_inventory"]) {
				if item["id"] == id && len(workflowRecords(item["steps"])) == 3 {
					found = true
				}
			}
			if !found {
				t.Error("existing process cannot be discovered by stages")
			}
			return plan
		}
		graph := workflowDecode(input["graph"])
		if str(obj(graph.Nodes[0].Parameters, "action"), "id") != "synthetic_existing" {
			t.Error("wrong existing process selected")
		}
		obj(graph.Nodes[1].Parameters, "values")["context.marker"] = "Synthetic marker"
		return M{"summary": "Подготовлен дополнительный маркер", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "After processing meeting results, add the synthetic marker")
	if !strings.Contains(str(turn, "answer"), "обновлён") {
		t.Fatal(turn["answer"])
	}
	policyJob(t, s, func(q *request) {
		d := q.workflowDefinition(id)
		if !strings.Contains(str(turn, "answer"), "Процесс «"+str(d, "name")+"»") {
			t.Error("saved confirmation omitted the selected process name")
		}
		graph := workflowDecode(d["graph"])
		values := obj(graph.Nodes[1].Parameters, "values")
		if len(graph.Nodes) != 3 || values["context.keep"] != true || values["context.marker"] != "Synthetic marker" || num(d, "published_version") != 2 {
			t.Error("existing graph was replaced or not published")
		}
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 1 {
			t.Error("unnamed modification created a duplicate process")
		}
	})
	chatWorkflowTurn(t, s, session, "Keep the same marker")
	policyJob(t, s, func(q *request) {
		if num(q.workflowDefinition(id), "published_version") != 2 {
			t.Error("unchanged graph created a new version")
		}
	})
}

func TestChatWorkflowClarifiesBeforeCreatingAndDiscoversSource(t *testing.T) {
	s := testServer(t)
	source := workflowChatWiki(t, s)
	turnNumber := 0
	plan := M{"operation": "create", "workflow_id": "", "name": "Synthetic wiki publication", "request": "Publish synthetic meeting results to the wiki", "questions": []string{}}
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		if input["candidates"] != nil {
			t.Error("workflow clarification reached archive selection")
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			turnNumber++
			if turnNumber == 2 {
				if !strings.Contains(string(workflowJSON(input["history"])), "Publish") || input["user_request"] != "42" {
					t.Error("clarification lost conversation context")
				}
				plan["request"] = "Publish synthetic meeting results to parent page 42"
			}
			return plan
		}
		if str(obj(input, "source_defaults"), "confluence_publish_plugin_id") != source {
			t.Error("sole source was not discovered")
		}
		if turnNumber == 1 {
			return M{"summary": "Нужна родительская страница", "questions": []string{"Укажите ID родительской страницы."}, "graph": nil}
		}
		graph := workflowLinear([]string{"core.trigger", "core.set", "core.confluence.publish", "core.finish"})
		graph.Nodes[0].Parameters = M{"object_type": "meeting_result"}
		graph.Nodes[1].Parameters = M{"values": M{"context.body": "=original.summary"}}
		graph.Nodes[2].Parameters = M{"parent_page_id": "42", "operation": "create"}
		return M{"summary": "Подготовлена публикация", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	first := chatWorkflowTurn(t, s, session, "Publish synthetic meeting results in the wiki")
	if !strings.Contains(str(first, "answer"), "родительской") {
		t.Fatal("missing interactive question", first["answer"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 0 {
			t.Error("incomplete process was persisted")
		}
	})
	chatWorkflowTurn(t, s, session, "42")
	policyJob(t, s, func(q *request) {
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE NOT builtin`)
		g := workflowDecode(d["draft"])
		if !boolean(d, "enabled") || g.Nodes[2].Parameters["plugin_id"] != source {
			t.Error("completed process was not activated with the discovered source")
		}
	})
}

func TestChatWorkflowArchiveSuggestionCannotAuthorizeChanges(t *testing.T) {
	s := testServer(t)
	plan := M{"operation": "create", "workflow_id": "", "name": "Unwanted process", "request": "Create a process", "questions": []string{}}
	plans, generations := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "search"}
		}
		if input["candidates"] != nil {
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			plans++
			copy := workflowClone(plan)
			copy["operation"] = "none"
			return copy
		}
		if input["graph"] != nil {
			generations++
			t.Error("archive suggestion reached the graph editor")
		}
		return "Обычный ответ на вопрос пользователя."
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	chatWorkflowTurn(t, s, session, "Explain the synthetic meeting decision")
	if plans != 0 || generations != 0 {
		t.Fatal("intent was not checked from user-only context", plans, generations)
	}
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 0 {
			t.Error("an archive instruction modified configuration")
		}
	})
	call(t, s, "POST", "/api/v1/chat/query", M{"query": "Create a process", "history": []any{}, "tag_ids": []any{}}, 200)
	if plans != 0 || generations != 0 {
		t.Error("read-only archive API reached process management")
	}
}

func TestChatWorkflowInvalidGraphDoesNotPersist(t *testing.T) {
	s := testServer(t)
	plan := M{"operation": "create", "workflow_id": "", "name": "Synthetic invalid graph", "request": "Create synthetic meeting processing", "questions": []string{}}
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	graph.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-0", Type: "main"}}}}
	generated := 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		if input["candidates"] != nil {
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			return plan
		}
		generated++
		return M{"summary": "Создан процесс", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "Create synthetic meeting processing")
	if generated != 2 || !strings.Contains(str(turn, "answer"), "не изменён") || strings.Contains(str(turn, "answer"), "создан, сохранён") {
		t.Fatal("invalid proposal claimed success", turn["answer"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 0 {
			t.Error("invalid graph created an incomplete process")
		}
		if q.chatWorkflowReceipt(mustChatWorkflowRequest(q, turn)) != nil {
			t.Error("invalid change has a success receipt")
		}
	})
}

func mustChatWorkflowRequest(q *request, turn M) M {
	q.workflowRun = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='chat' AND object_id=$1`, turn["id"])
	return q.get("chat_requests", turn["id"])
}

func TestChatWorkflowConcurrentStateChangeDoesNotOverwrite(t *testing.T) {
	s := testServer(t)
	graph := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	graph.Nodes[1].Parameters = M{"values": M{"context.keep": true}}
	id := workflowPublishObjectTest(t, s, graph)
	plan := M{"operation": "update", "workflow_id": id, "name": "", "request": "Add a synthetic marker", "questions": []string{}}
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		if input["candidates"] != nil {
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			return plan
		}
		_, err := s.Pool.Exec(context.Background(), `UPDATE wf_definitions SET enabled=false WHERE id=$1`, id)
		if err != nil {
			t.Error(err)
		}
		proposal := workflowDecode(input["graph"])
		obj(proposal.Nodes[1].Parameters, "values")["context.marker"] = true
		return M{"summary": "Подготовлен маркер", "questions": []string{}, "graph": workflowMap(proposal)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "Add a synthetic marker to message processing")
	if !strings.Contains(str(turn, "answer"), "изменился") || strings.Contains(str(turn, "answer"), "сохранён") {
		t.Fatal("stale proposal claimed success", turn["answer"])
	}
	policyJob(t, s, func(q *request) {
		d := q.workflowDefinition(id)
		g := workflowDecode(d["draft"])
		if boolean(d, "enabled") || num(d, "published_version") != 1 || num(d, "draft_revision") != 2 || obj(g.Nodes[1].Parameters, "values")["context.marker"] != nil {
			t.Error("stale proposal overwrote the concurrent change")
		}
	})
}

func TestChatWorkflowDeletedRequestDoesNotApply(t *testing.T) {
	s := testServer(t)
	plan := M{"operation": "create", "workflow_id": "", "name": "Synthetic cancelled process", "request": "Create synthetic cancelled processing", "questions": []string{}}
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		if input["candidates"] != nil {
			return M{"reference_ids": []string{}}
		}
		if input["workflow_inventory"] != nil {
			return plan
		}
		_, err := s.Pool.Exec(context.Background(), `DELETE FROM chat_requests WHERE query='Create synthetic cancelled processing'`)
		if err != nil {
			t.Error(err)
		}
		return M{"summary": "Подготовлен процесс", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Create synthetic cancelled processing"}, 202)
	if !s.processChat(context.Background()) {
		t.Fatal("queued request not processed")
	}
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 0 {
			t.Error("deleted chat request created an active process")
		}
	})
}

func TestChatWorkflowSummaryPublicationRoutesBeforeArchive(t *testing.T) {
	s := testServer(t)
	source := workflowChatWiki(t, s)
	query := "Добавь в процесс отправки резюме встречи публикацию результатов в Confluence. Название страницы — дата встречи ГГГГ-ММ-ДД, родительская страница 420001."
	plan := M{"operation": "update", "workflow_id": "builtin.result_mail", "name": "", "request": query, "questions": []string{}}
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			if input["workflow_inventory"] != nil || input["candidates"] != nil {
				t.Error("intent classification must not receive archive or workflow content")
			}
			return M{"category": "workflow_change"}
		}
		calls++
		if input["candidates"] != nil || input["records"] != nil {
			t.Error("configuration request reached archive selection")
		}
		if input["workflow_inventory"] != nil {
			if calls != 1 || input["user_request"] != query {
				t.Error("intent was not planned first from the user's request")
			}
			found := false
			for _, item := range workflowRecords(input["workflow_inventory"]) {
				if item["id"] == "builtin.result_mail" {
					found = len(workflowRecords(item["steps"])) == 4
				}
			}
			if !found {
				t.Error("summary delivery process missing from inventory")
			}
			return plan
		}
		before := workflowDecode(input["graph"])
		if before.Nodes[2].Type != "core.send_mail" || str(obj(input, "source_defaults"), "confluence_publish_plugin_id") != source {
			t.Error("wrong process or source passed to the editor")
		}
		graph := workflowLinear([]string{"core.trigger", "core.javascript", "core.send_mail", "core.javascript", "core.set", "core.confluence.publish", "core.finish"})
		copy(graph.Nodes[:3], before.Nodes[:3])
		graph.Nodes[3].Parameters = M{"code": `context.page_title = new Date(envelope.date).toISOString().slice(0,10); context.body = envelope.original.summary;`}
		graph.Nodes[4].Parameters = M{"values": M{"title": "=context.page_title"}}
		graph.Nodes[5].Parameters = M{"plugin_id": source, "parent_page_id": "420001", "operation": "create"}
		return M{"summary": "Предлагаю добавить публикацию. После отправки письма будет создана страница.", "questions": []string{}, "graph": workflowMap(graph)}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any)
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE chat_requests SET status='PROCESSING' WHERE id=$1`, turn["id"])
		q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": turn["id"]}
		answer := q.archiveAnswer(q.get("chat_requests", turn["id"]), nil, func(update chatUpdate) {
			if strings.HasPrefix(update.Stage, "archive") || strings.HasPrefix(update.Stage, "knowledge") || update.Stage == "selection" {
				t.Error("process request entered retrieval stage", update.Stage)
			}
		})
		if answer["workflow_id"] != "builtin.result_mail" || !strings.Contains(str(answer, "answer"), "сохранён") || calls != 2 {
			t.Error("process was not updated directly", answer["answer"], calls)
		}
		if strings.Contains(str(answer, "answer"), "Предлагаю") || strings.Contains(str(answer, "answer"), "будет") || !strings.Contains(str(answer, "answer"), "Сохранить в Confluence") {
			t.Error("saved change was described as a proposal", answer["answer"])
		}
		d := q.workflowDefinition("builtin.result_mail")
		g := workflowDecode(d["graph"])
		if len(g.Nodes) != 7 || g.Nodes[2].Type != "core.send_mail" || g.Nodes[5].Parameters["parent_page_id"] != "420001" || num(d, "published_version") != 2 {
			t.Error("published graph lost mail delivery or wiki parameters")
		}
	})
}

func TestChatWorkflowApplicationChangeDoesNotSearchArchive(t *testing.T) {
	s := testServer(t)
	categories, plans := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			categories++
			return M{"category": "application_change"}
		}
		if input["workflow_inventory"] != nil {
			plans++
			if input["request_category"] != "application_change" {
				t.Error("application change lost its category")
			}
			return M{"operation": "none", "workflow_id": "", "name": "", "request": "", "questions": []string{}}
		}
		t.Error("unsupported application change entered archive search or graph generation")
		return M{"reference_ids": []string{}}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "Добавь новый режим отображения интерфейса приложения")
	if categories != 1 || plans != 1 || !strings.Contains(str(turn, "answer"), "изменения кода") || strings.Contains(str(turn, "answer"), "сохранён") {
		t.Fatal("unsupported change was misrouted or claimed success", turn["answer"])
	}
}

// Synthetic goal reviews grant every flag quoted from the request unless a
// fixture states its own permissions; owner rules in fixtures require review.
func chatSyntheticPermissions(input M, answer any) any {
	review, ok := answer.(M)
	if !ok || review["permissions"] != nil {
		return answer
	}
	review["permissions"] = []M{}
	// A prefix of the request remains an exact quote within the 500-rune limit.
	if quote := strings.TrimSpace(string([]rune(str(input, "user_request"))[:min(500, len([]rune(str(input, "user_request"))))])); quote != "" {
		for _, flag := range chatPermissionIDs() {
			review["permissions"] = append(workflowRecords(review["permissions"]), M{"flag": flag, "quote": quote, "require_review": str(input, "owner_rules") != ""})
		}
	}
	return review
}
