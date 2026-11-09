package server

import (
	"fmt"
	"strings"
	"testing"
)

func failedContinuationFixture(t *testing.T, uncertain ...bool) (*Server, M, M) {
	t.Helper()
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-continuation"), "references/guide.md": []byte("SYNTHETIC_METHOD_GUIDE")}), "", 201)
	parent := chatContextFixture(t, s, "", "SYNTHETIC_ORIGINAL: прочитай исходный запрос с учебной методикой.", true)
	foreign := chatContextFixture(t, s, "", "Independent synthetic source", true)
	var snapshot M
	policyJob(t, s, func(q *request) {
		snapshot = M{}
		if _, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "synthetic-continuation"}}, snapshot, parent); problem != "" {
			t.Fatal(problem)
		}
		file := q.one("SELECT id FROM skill_files WHERE skill_id='synthetic-continuation' AND path='references/guide.md'")
		if _, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read_file", "arguments": M{"file_id": file["id"], "limit": 1000}}, snapshot, parent); problem != "" {
			t.Fatal(problem)
		}
		ref := q.chatProgramStoreArtifact(parent, "", "Rejected synthetic program", M{"decision": M{"program": "SYNTHETIC_PRIVATE_PROGRAM"}})
		foreignRef := q.chatProgramStoreArtifact(foreign, "", "Independent artifact", M{"body": "FOREIGN_PRIVATE_BODY"})
		snapshot["decision_error"] = M{"error": "Synthetic rejection", "source_artifact": ref}
		snapshot["program_artifacts"] = M{"foreign": foreignRef}
		snapshot["understanding"] = M{"goal": parent["query"], "scope": []string{"Read only"}, "completion_criteria": []string{"Original text read"}}
		snapshot["execution_plan"] = syntheticChatExecutionState()
		snapshot["program_ledger"] = M{"saved": M{"status": "COMPLETED", "side_effects": true, "result": M{"id": newID()}}}
		if len(uncertain) > 0 && uncertain[0] {
			obj(snapshot, "program_ledger")["uncertain"] = M{"status": "STARTED", "side_effects": true, "run_id": newID()}
		}
		seedFailedContinuationCheckpoint(q, parent, snapshot)
	})
	return s, parent, snapshot
}

func seedFailedContinuationCheckpoint(q *request, parent, snapshot M) {
	q.workflowSeed()
	graph := workflowLinear([]string{"core.trigger", "core.finish"})
	graph.Nodes[0].Parameters = M{"object_type": "chat"}
	env := M{"date": nil, "source": M{"id": nil, "kind": "chat.requested", "object_id": parent["id"], "revision": ""}, "sender": nil, "participants": []any{}, "title": "", "original": parent, "context": M{"tool_agent": snapshot}}
	run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(parent, "id"), "", nil)
	q.wfExec("UPDATE wf_steps SET state='CANCELLED' WHERE run_id=$1", run["id"])
	q.wfExec("UPDATE wf_runs SET state='FAILED' WHERE id=$1", run["id"])
	q.exec("UPDATE chat_requests SET status='FAILED',created_at=now()-interval '1 minute' WHERE id=$1", parent["id"])
}

func TestRepeatedContinuationRetainsOriginalSourceAndPlan(t *testing.T) {
	s, parent, originalState := failedContinuationFixture(t)
	second := chatContextFixture(t, s, str(parent, "session_id"), "Продолжи", false)
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(second, M{"continuation_request_id": parent["id"]})
		agent := M{}
		if !q.chatRestoreContinuation(second, agent) {
			t.Fatal("initial source not restored")
		}
		// The first model call fails before a new plan or working document.
		seedFailedContinuationCheckpoint(q, second, agent)
	})
	third := chatContextFixture(t, s, str(parent, "session_id"), "Продолжи ещё раз", false)
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(third, M{"continuation_request_id": second["id"]})
		agent := M{}
		if !q.chatRestoreContinuation(third, agent) {
			t.Fatal("second continuation not restored")
		}
		context := obj(agent, "continuation")
		if obj(context, "source")["request_id"] != parent["id"] || obj(context, "latest_source")["request_id"] != second["id"] || hash(context["execution_plan"]) != hash(originalState["execution_plan"]) {
			t.Fatal("a continue message replaced the original task or plan", context)
		}
		if len(q.chatActiveSkills(agent)) != 1 {
			t.Fatal("method lost on a repeated continuation")
		}
	})
}

func TestContinuationRestoresMethodBeforeWorkingArtifact(t *testing.T) {
	s, parent, previous := failedContinuationFixture(t, true)
	current := chatContextFixture(t, s, str(parent, "session_id"), "Продолжи", false)
	policyJob(t, s, func(q *request) {
		q.chatRememberTaskSelection(current, M{"continuation_request_id": parent["id"]})
		agent := M{}
		if !q.chatRestoreContinuation(current, agent) {
			t.Fatal("failed task checkpoint was ignored")
		}
		active := q.chatActiveSkills(agent)
		resources := q.chatSkillResourceContext(agent["skill_resource_refs"], active)
		if len(active) != 1 || active[0]["id"] != "synthetic-continuation" || active[0]["status"] != "active" || !strings.Contains(string(workflowJSON(resources)), "SYNTHETIC_METHOD_GUIDE") {
			t.Fatal("method or versioned resources lost", active, resources)
		}
		continuation := obj(agent, "continuation")
		if hash(continuation["execution_plan"]) != hash(previous["execution_plan"]) || len(obj(agent, "execution_plan")) != 0 {
			t.Fatal("prior plan was lost or silently accepted for a new request")
		}
		source := obj(continuation, "source")
		if source["reader"] != "core.chat_context.read_message" || obj(source, "arguments")["request_id"] != parent["id"] {
			t.Fatal("message source became an untyped context id", source)
		}
		refs := chatProgramInputArtifacts(agent)
		program := obj(refs, "continuation_program")
		if program["id"] != obj(obj(previous, "decision_error"), "source_artifact")["id"] || program["path"] != "/decision" || refs["foreign"] != nil {
			t.Fatal("artifact pointer lost or cross-session data admitted", refs)
		}
		if strings.Contains(string(workflowJSON(continuation)), "SYNTHETIC_PRIVATE_PROGRAM") || strings.Contains(string(workflowJSON(agent)), "FOREIGN_PRIVATE_BODY") {
			t.Fatal("source bodies copied into continuation metadata")
		}
		ledger := obj(agent, "program_ledger")
		if obj(ledger, "saved")["status"] != "COMPLETED" || obj(ledger, "uncertain")["status"] != "UNKNOWN" {
			t.Fatal("completed or unconfirmed effects were not preserved safely")
		}
		before := hash(agent)
		if q.chatRestoreContinuation(current, agent) || hash(agent) != before {
			t.Fatal("restoration repeated or overwrote newer state")
		}
	})
}

func TestContinuationRespectsSelectionAndMethodLifecycle(t *testing.T) {
	for _, mode := range []string{"independent", "foreign", "reset", "unselected", "disabled", "changed"} {
		t.Run(mode, func(t *testing.T) {
			s, parent, _ := failedContinuationFixture(t)
			session := str(parent, "session_id")
			if mode == "foreign" {
				session = ""
			}
			current := chatContextFixture(t, s, session, "Обсуди исходное поручение; ничего не меняй", false)
			policyJob(t, s, func(q *request) {
				if mode == "reset" {
					q.exec("UPDATE chat_requests SET context_valid=false WHERE id=$1", parent["id"])
				}
				if mode != "independent" {
					q.chatRememberTaskSelection(current, M{"continuation_request_id": parent["id"]})
				}
				switch mode {
				case "unselected":
					q.exec("INSERT INTO chat_skill_preferences(session_id,skill_id,active) VALUES($1,'synthetic-continuation',false)", current["session_id"])
				case "disabled":
					q.exec("UPDATE installed_skills SET enabled=false WHERE id='synthetic-continuation'")
				case "changed":
					q.exec("UPDATE installed_skills SET digest=$1 WHERE id='synthetic-continuation'", strings.Repeat("a", 64))
				}
				agent := M{}
				restored := q.chatRestoreContinuation(current, agent)
				if mode == "independent" || mode == "foreign" || mode == "reset" {
					if restored || len(workflowRecords(agent["skills"])) != 0 {
						t.Fatal("unselected or inaccessible source was inherited")
					}
					return
				}
				q.chatActivateContextSkills(current, agent)
				for _, skill := range q.chatActiveSkills(agent) {
					if skill["status"] == "active" {
						t.Fatal("restoration bypassed current method selection/version", mode)
					}
				}
			})
		})
	}
}

func TestContinuationProvidesSourceReadersWithoutDiscovery(t *testing.T) {
	catalog := []M{{"id": "core.chat_context.read"}, {"id": "core.chat_context.read_message"}, {"id": "core.chat_context.list_messages"}, {"id": "synthetic:large", "instructions": strings.Repeat("unrelated ", 30000)}}
	available := chatAvailableTools(catalog, nil, 16384)
	for _, id := range []string{"core.chat_context.read_message", "core.chat_context.list_messages"} {
		if chatProgramTool(available, id) == nil {
			t.Fatal("typed source reader hidden by the catalog budget", id)
		}
	}
}

func TestContinuationMessageIdCannotMasqueradeAsArtifact(t *testing.T) {
	s := testServer(t)
	parent := chatContextFixture(t, s, "", "Synthetic source text", true)
	policyJob(t, s, func(q *request) {
		defer func() {
			failure, ok := recover().(apiError)
			if !ok || failure.Status != 404 || !strings.Contains(failure.Detail, "core.chat_context.read_message") {
				t.Fatal("wrong identifier namespace was not explained", failure)
			}
		}()
		q.chatContextRecord(str(parent, "id"), str(parent, "session_id"), false)
		t.Fatal("message accepted as a working artifact")
	})
}

func TestContinuationUsesInheritedMethodWithoutUserHints(t *testing.T) {
	s, parent, _ := failedContinuationFixture(t)
	plans := 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools", "continuation_request_id": parent["id"]}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Исходник прочитан с учебной методикой.", "completion": M{"status": "achieved", "basis": "Original source read with the inherited method"}}
		}
		plans++
		active := workflowRecords(input["active_skills"])
		if len(active) != 1 || active[0]["id"] != "synthetic-continuation" || len(workflowRecords(input["user_updates"])) != 0 {
			t.Error("continuation lost its method or required operator hints", active)
		}
		p := syntheticChatProgram()
		p["understanding"] = M{"goal": "Прочитать исходник с учебной методикой", "scope": []string{"Только чтение"}, "completion_criteria": []string{"Исходный текст прочитан"}}
		p["program"] = `const ref=input.continuation.source;const source=await tools.call(ref.reader,ref.arguments,{step_id:"source"});return {model_output:{found:source.text.includes("SYNTHETIC_ORIGINAL")}};`
		p["declarations"] = []M{{"step_id": "source", "tool_id": "core.chat_context.read_message", "side_effects": false, "expected_result": "Original source text", "max_calls": 1, "require_review": false}}
		p["assertions"] = []string{`source.text.includes("SYNTHETIC_ORIGINAL")`}
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": parent["session_id"], "query": "Продолжи"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 80)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 1 {
		t.Fatal("continuation needed repair despite a complete source snapshot", row["status"], row["error"], plans)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT jsonb_array_length(user_updates) n FROM chat_requests WHERE id=$1`, turn["id"]), "n") != 0 {
			t.Fatal("restoration manufactured user instructions")
		}
		if !strings.Contains(fmt.Sprint(q.chatTaskSnapshot(row)["source_requests"]), str(parent, "id")) {
			t.Fatal("canonical source link lost")
		}
	})
}
