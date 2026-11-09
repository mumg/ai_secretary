package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func syntheticDiscoveredProgram(write bool) M {
	plan := syntheticChatProgram()
	query, id, args, assertion := "возможности приложения", "core.application.capabilities", `{section:"plugins",limit:20}`, "Array.isArray(result.items)"
	if write {
		query, id, args, assertion = "core.create_task", "core.create_task", `{title:"Synthetic discovered task"}`, "typeof result.id==='string'"
	}
	plan["program"] = fmt.Sprintf(`const found=await tools.search(%q,{step_id:"search"}); const tool=found.items.find(t=>t.id===%q); assert(tool && tool.input_schema,"contract found"); const result=await tools.call(tool.id,%s,{step_id:"discovered"}); return result;`, query, id, args)
	plan["declarations"] = []M{
		{"step_id": "search", "tool_id": "core.tools.search", "side_effects": false, "expected_result": "Tool contract", "max_calls": 1, "require_review": false},
		{"step_id": "discovered", "tool_id": "", "tool_query": query, "side_effects": write, "expected_result": "Synthetic requested result", "max_calls": 1, "require_review": false},
	}
	plan["assertions"], plan["call_budget"] = []string{assertion}, 2
	if write {
		plan["understanding"] = M{"goal": "Create a synthetic task after approval", "completion_criteria": []string{"One task created"}, "scope": []string{"One synthetic task"}}
	}
	return plan
}

func TestChatProgramDiscoveryRequiresHostReceiptAndCurrentContract(t *testing.T) {
	plan := syntheticDiscoveredProgram(false)
	catalog := []M{{"id": "core.tools.search", "side_effects": false}}
	if problem := chatProgramValidation(plan, catalog); problem != "" {
		t.Fatal("dynamic target still requires prior contract", problem)
	}
	if _, err := parseLLMContent(string(workflowJSON(plan)), "ChatProgramPlan"); err != nil {
		t.Fatal("dynamic declaration rejected by model schema", err)
	}
	p := M{"plan": plan}
	call := M{"tool_id": "synthetic:read", "options": M{"step_id": "discovered"}}
	if chatProgramDeclaration(p, call) != nil {
		t.Fatal("unknown tool accepted without host search")
	}
	tool := M{"id": "synthetic:read", "input_schema": toolObject(M{}), "side_effects": false}
	d := workflowRecords(plan["declarations"])[1]
	query := str(d, "tool_query")
	chatProgramRememberSearch(p, "synthetic:forged", M{"query": query}, M{"items": []M{tool}})
	if chatProgramDeclaration(p, call) != nil {
		t.Fatal("non-search result forged a receipt")
	}
	chatProgramRememberSearch(p, "core.tools.search", M{"query": "another query"}, M{"items": []M{tool}})
	if chatProgramDeclaration(p, call) != nil {
		t.Fatal("unrelated search authorized target")
	}
	chatProgramRememberSearch(p, "core.tools.search", M{"query": query}, M{"items": []M{tool}})
	if chatProgramDeclaration(p, call) == nil || chatProgramDiscoveryProblem(p, d, tool) != "" {
		t.Fatal("valid search receipt rejected")
	}
	call["options"] = M{}
	if chatProgramDeclaration(p, call) != nil {
		t.Fatal("dynamic call accepted without step_id")
	}
	tool["side_effects"] = true
	if chatProgramDiscoveryProblem(p, d, tool) == "" {
		t.Fatal("changed contract accepted")
	}
	if problem := chatProgramValidation(syntheticDiscoveredProgram(true), catalog); problem != "" {
		t.Fatal("declared dynamic write was rejected", problem)
	}
}

func TestChatProgramDiscoveryContinuesAfterRestartWithoutReplanning(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(fmt.Sprint("write=", write), func(t *testing.T) {
			s := testServer(t)
			planning, final := 0, 0
			plan := syntheticDiscoveredProgram(write)
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "program_verified") {
					// The final assessment may replan with a new program, so it
					// keeps tool contracts but not the executed source code.
					if obj(input, "program_plan")["program"] != nil {
						t.Error("final answer still carries executed program code")
					}
					final++
					return M{"action": "answer", "answer": "Готово.", "completion": M{"status": "achieved", "basis": "Result verified"}}
				}
				planning++
				if len(obj(input, "program_error")) > 0 {
					t.Errorf("unexpected replanning: %v", input["program_error"])
				}
				return workflowClone(plan)
			}, nil, func(input M) any {
				if !write {
					return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
				}
				return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": "task_write", "quote": "Создай учебную задачу", "require_review": true}}}
			})
			query := "Покажи возможности приложения"
			if write {
				query = "Создай учебную задачу после моего подтверждения"
			}
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": query}, 202).(map[string]any))
			s.processChat(context.Background())
			searchDone := false
			for i := 0; i < 40 && !searchDone; i++ {
				pumpToolWorkflow(t, s, 1)
				policyJob(t, s, func(q *request) {
					searchDone = num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='result'`, turn["id"]), "n") > 0
				})
			}
			if !searchDone {
				t.Fatal("search never completed")
			}
			chatProgramVMs.Lock()
			clear(chatProgramVMs.items)
			chatProgramVMs.Unlock()
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 40)
			if write {
				var review M
				policyJob(t, restarted, func(q *request) {
					if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title='Synthetic discovered task'`), "n") != 0 {
						t.Fatal("discovery bypassed review")
					}
					review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
				})
				if len(review) == 0 {
					t.Fatal("concrete action has no approval")
				}
				call(t, restarted, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
				chatProgramVMs.Lock()
				clear(chatProgramVMs.items)
				chatProgramVMs.Unlock()
				pumpToolWorkflow(t, restarted, 40)
			}
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			if row["status"] != "COMPLETED" || planning != 1 || final != 1 {
				t.Fatal("search caused extra planning or bypassed the permission gate", row["status"], row["error"], planning, final)
			}
			policyJob(t, restarted, func(q *request) {
				tools := q.rows(`SELECT details->>'tool_id' AS tool FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"])
				if len(tools) != 2 {
					t.Fatal("search or execution repeated", tools)
				}
				if write && num(q.one(`SELECT count(*) AS n FROM tasks WHERE title='Synthetic discovered task'`), "n") != 1 {
					t.Fatal("write repeated after restart")
				}
			})
		})
	}
}

func TestChatProgramDiscoveryCannotBypassWritePreflight(t *testing.T) {
	for _, scenario := range []string{"undeclared_effect", "invalid_arguments", "permission_denied"} {
		t.Run(scenario, func(t *testing.T) {
			s := testServer(t)
			plan := syntheticDiscoveredProgram(true)
			if scenario == "undeclared_effect" {
				declarations := workflowRecords(plan["declarations"])
				declarations[1]["side_effects"] = false
				plan["declarations"] = declarations
			}
			if scenario == "invalid_arguments" {
				plan["program"] = strings.Replace(str(plan, "program"), `{title:"Synthetic discovered task"}`, `{title:[]}`, 1)
			}
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				return workflowClone(plan)
			}, nil, func(M) any {
				if scenario == "permission_denied" {
					return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
				}
				return M{"faithful": true, "issues": []string{}, "permissions": []M{{"flag": "task_write", "quote": "Создай учебную задачу", "require_review": false}}}
			})
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай учебную задачу"}, 202).(map[string]any))
			s.processChat(context.Background())
			failed := false
			for i := 0; i < 40 && !failed; i++ {
				pumpToolWorkflow(t, s, 1)
				policyJob(t, s, func(q *request) {
					failed = num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='program_error'`, turn["id"]), "n") > 0
				})
			}
			if !failed {
				t.Fatal("invalid dynamic write was not rejected")
			}
			if scenario == "permission_denied" {
				policyJob(t, s, func(q *request) {
					if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='program_error' AND details::text LIKE '%task_write%'`, turn["id"]), "n") == 0 {
						t.Fatal("missing flag did not name the denied tool permission")
					}
				})
			}
			policyJob(t, s, func(q *request) {
				if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title='Synthetic discovered task'`), "n") != 0 {
					t.Fatal("invalid dynamic write executed")
				}
				if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'='core.create_task'`, turn["id"]), "n") != 0 {
					t.Fatal("invalid action was dispatched")
				}
			})
		})
	}
}

func TestChatProgramSearchContractsCarryToNextProgram(t *testing.T) {
	p, agent := M{}, M{}
	tool := M{"id": "synthetic:preview", "input_schema": M{"type": "object", "required": []string{"file_id"}}}
	chatProgramRememberSearch(p, "core.tools.search", M{"query": "synthetic preview"}, M{"items": []M{tool}}, agent)
	if chatProgramTool(workflowRecords(agent["loaded"]), "synthetic:preview") == nil {
		t.Fatal("discovered contract did not survive program boundary")
	}
}
