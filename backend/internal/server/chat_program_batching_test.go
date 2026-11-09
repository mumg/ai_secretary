package server

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestChatProgramParallelBatchesPreserveOrderAndReplay(t *testing.T) {
	for _, restart := range []bool{false, true} {
		for _, count := range []int{0, 8, 10, 65} {
			t.Run(fmt.Sprintf("count=%d/restart=%t", count, restart), func(t *testing.T) {
				code := `const results=await tools.parallel(Array.from({length:input.count},(_,i)=>({tool:"synthetic.preview",arguments:{slide:i},options:{step_id:"preview"}})));return {results};`
				state := M{"version": 2, "history": []M{}}
				var resume any
				started := 0
				for {
					out, err := chatProgramRun(context.Background(), code, M{"count": count}, state, resume, "fixed", time.Second, []string{"results.length===input.count && results.every((r,i)=>r.slide===i)"})
					if err != nil {
						t.Fatal(err)
					}
					if out["kind"] == "done" {
						if started != count {
							t.Fatal("calls lost or repeated", started, count)
						}
						break
					}
					calls := workflowRecords(obj(out, "value")["calls"])
					want := min(chatProgramParallelLimit, count-started)
					if len(calls) != want || !boolean(obj(out, "value"), "parallel") {
						t.Fatal("incorrect pool batch", len(calls), want)
					}
					values := []M{}
					for _, call := range calls {
						if num(obj(call, "arguments"), "slide") != float64(started) || str(obj(call, "options"), "step_id") != "preview" {
							t.Fatal("call order or options changed", call, started)
						}
						values = append(values, M{"slide": started})
						started++
					}
					state = obj(out, "checkpoint")
					if restart {
						state = chatProgramRestartState(out)
					}
					resume = values
				}
			})
		}
	}
}

func TestChatProgramCallCountsAreIndependentOfPoolSize(t *testing.T) {
	catalog := []M{{"id": "core.application.capabilities", "side_effects": true}}
	for _, count := range []int{10, 65} {
		plan := syntheticChatProgram()
		plan["call_budget"] = count
		plan["declarations"] = []M{{"step_id": "preview", "tool_id": "core.application.capabilities", "side_effects": true, "max_calls": count}}
		if problem := chatProgramValidation(plan, catalog); problem != "" {
			t.Fatal("pool size rejected a valid plan", count, problem)
		}
		// The response schemas must also admit the complete generated plan.
		for _, name := range []string{"ChatProgramPlan", "ChatProgramFinal"} {
			wire := syntheticChatProgram()
			wire["call_budget"] = count
			declarations := workflowRecords(wire["declarations"])
			declarations[0]["max_calls"] = count
			wire["declarations"] = declarations
			if name == "ChatProgramFinal" {
				wire = syntheticFinalReplan(wire)
			}
			if _, err := parseLLMContent(string(workflowJSON(wire)), name); err != nil {
				t.Fatal("response schema still caps call count", name, count, err)
			}
		}
		plan["call_budget"] = count - 1
		if chatProgramValidation(plan, catalog) != "declared call budget exceeded" {
			t.Fatal("declaration accounting was bypassed")
		}
	}
}

func TestChatProgramManyToolGroupsSurviveRestart(t *testing.T) {
	for _, parallelPromises := range []bool{false, true} {
		code := `const results=[];for(let i=0;i<40;i++)results.push(await tools.call("synthetic.read",{i}));return {results};`
		if parallelPromises {
			code = `const results=await Promise.all(Array.from({length:40},(_,i)=>tools.call("synthetic.read",{i})));return {results};`
		}
		state := M{"version": 2, "history": []M{}}
		var resume any
		for i := 0; i <= 40; i++ {
			out, err := chatProgramRun(context.Background(), code, M{}, state, resume, "fixed", time.Second, []string{"results.length===40 && results.every((r,i)=>r.i===i)"})
			if err != nil {
				t.Fatal("tool count confused with concurrency", parallelPromises, i, err)
			}
			if i == 40 {
				if out["kind"] != "done" {
					t.Fatal("program not completed", out)
				}
				break
			}
			calls := workflowRecords(obj(out, "value")["calls"])
			if len(calls) != 1 || num(obj(calls[0], "arguments"), "i") != float64(i) {
				t.Fatal("tool repeated or out of order", i, out)
			}
			state, resume = chatProgramRestartState(out), M{"i": i}
		}
	}
}

func TestChatProgramBatchesEffectsWithoutReplanning(t *testing.T) {
	s := testServer(t)
	plans := 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебные записи сохранены.", "completion": M{"status": "achieved", "basis": "Ten saved records"}}
		}
		plans++
		p := syntheticChatProgram()
		p["understanding"] = M{"goal": "Сохранить десять учебных записей", "completion_criteria": []string{"Сохранены ровно десять записей"}, "scope": []string{"Только рабочая память учебного чата"}}
		p["program"] = `const results=await tools.parallel(Array.from({length:10},(_,i)=>({tool:"core.chat_context.save",arguments:{title:"Synthetic batch "+i,value:{index:i}},options:{step_id:"save"}})));return {model_output:{count:results.length}};`
		p["declarations"] = []M{{"step_id": "save", "tool_id": "core.chat_context.save", "side_effects": true, "expected_result": "Ten saved records", "max_calls": 10, "require_review": false}}
		p["call_budget"], p["assertions"] = 12, []string{"results.length===10 && results.every(r=>typeof r.id==='string')"}
		return p
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Сохрани десять учебных записей"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 120)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 1 {
		t.Fatal("batching required model correction", row["status"], row["error"], plans)
	}
	policyJob(t, s, func(q *request) {
		if n := num(q.one(`SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title LIKE 'Synthetic batch %'`, turn["session_id"]), "n"); n != 10 {
			t.Fatal("effects lost or repeated", n)
		}
		rows := q.rows(`SELECT details FROM chat_activity WHERE request_id=$1 AND kind='program_suspended' ORDER BY id`, turn["id"])
		if len(rows) != 2 || len(stringsArray(obj(rows[0], "details")["steps"])) != 8 || len(stringsArray(obj(rows[1], "details")["steps"])) != 2 {
			t.Fatal("workflow did not execute 8 + 2", rows)
		}
	})
}
