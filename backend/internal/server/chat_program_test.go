package server

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestChatProgramReplaysLoopWithoutRepeatingTools(t *testing.T) {
	code := `const rows=[]; for (const item of input.items) {const found=await tools.call("synthetic.read",{id:item}); rows.push(found.value);} return {rows};`
	state := M{"version": 2, "history": []M{}}
	var resume any
	for i := 0; i < 3; i++ {
		out, err := chatProgramRun(context.Background(), code, M{"items": []string{"one", "two"}}, state, resume, "2026-01-01T00:00:00Z", time.Second, []string{"rows.length===2"})
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			if out["kind"] != "call" {
				t.Fatal(out)
			}
			calls := workflowRecords(obj(out, "value")["calls"])
			if str(obj(calls[0], "arguments"), "id") != []string{"one", "two"}[i] {
				t.Fatal("replayed a previous iteration", out)
			}
			// Simulates a process restart: no JS object or VM survives serialization.
			state = chatProgramRestartState(out)
			resume = M{"value": i + 1}
		} else if out["kind"] != "done" || hash(obj(out, "value")["rows"]) != hash([]int{1, 2}) {
			t.Fatal(out)
		}
	}
}
func TestChatProgramParallelBranchesAndCondition(t *testing.T) {
	code := `let output=[];if(input.enabled){output=await tools.parallel([{tool:"synthetic.read",arguments:{id:1}},{tool:"synthetic.read",arguments:{id:2}}]);}else{skip("write","No input");}return output;`
	out, err := chatProgramRun(context.Background(), code, M{"enabled": true}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second, []string{"output.length===2"})
	if err != nil || out["kind"] != "call" || !boolean(obj(out, "value"), "parallel") {
		t.Fatal(out, err)
	}
	done, err := chatProgramRun(context.Background(), code, M{"enabled": true}, chatProgramRestartState(out), []any{M{"id": 1}, M{"id": 2}}, "fixed", time.Second, []string{"output.length===2"})
	if err != nil || done["kind"] != "done" {
		t.Fatal(done, err)
	}
	skipped, err := chatProgramRun(context.Background(), code, M{"enabled": false}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil || str(obj(skipped, "skipped"), "write") != "No input" {
		t.Fatal(skipped, err)
	}
}
func TestChatProgramRejectsAmbientStateAndBudgetExhaustion(t *testing.T) {
	for _, code := range []string{
		`return Date.now();`, `return Math.random();`, `return fetch("https://example.test");`,
		`return ({}).constructor.constructor("return this")();`, `return __state;`,
		`while(true){}`, `assert(false,"synthetic failure");`,
		`try { assert(false,"sticky failure"); } catch(e) {} return 1;`,
		`tools.call("synthetic.write",{}); return 1;`,
		`async function fail(){throw Error("unobserved");} fail();return 1;`,
	} {
		t.Run(code, func(t *testing.T) {
			_, err := chatProgramRun(context.Background(), code, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", 20*time.Millisecond)
			if err == nil {
				t.Fatal("unsafe program accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := chatProgramRun(ctx, `while(true){}`, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second); err == nil {
		t.Fatal("cancellation ignored")
	}
}
func TestChatProgramFinalAssertionsCannotBeBypassedByReturn(t *testing.T) {
	_, err := chatProgramRun(context.Background(), `const count=0;return {success:true};`, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second, []string{"count===1"})
	if err == nil || !strings.Contains(err.Error(), "Assertion") {
		t.Fatal(err)
	}
}
func syntheticChatProgram() M {
	return M{"action": "program", "mode": "batch", "understanding": M{"goal": "Прочитать каталог возможностей", "completion_criteria": []string{"Каталог прочитан"}, "scope": []string{"Только чтение"}}, "plan": []string{"Прочитать каталог"}, "current_step": "Прочитать каталог", "program": `const result=await tools.call("core.application.capabilities",{section:"plugins",limit:20});return result;`, "declarations": []M{{"step_id": "read", "tool_id": "core.application.capabilities", "side_effects": false, "expected_result": "Каталог", "max_calls": 1, "require_review": false}}, "assertions": []string{"Array.isArray(result.items)"}, "call_budget": 1}
}
func TestChatProgramDeclarationsRequireDeclaredEffects(t *testing.T) {
	plan := syntheticChatProgram()
	catalog := []M{{"id": "core.application.capabilities", "side_effects": false}}
	if problem := chatProgramValidation(plan, catalog); problem != "" {
		t.Fatal(problem)
	}
	declarations := workflowRecords(plan["declarations"])
	declarations[0]["side_effects"] = true
	plan["declarations"] = declarations
	if problem := chatProgramValidation(plan, catalog); problem != "" {
		t.Fatal("declared writes are supported by the only execution mode", problem)
	}
	declarations[0]["side_effects"] = false
	catalog[0]["side_effects"] = true
	if problem := chatProgramValidation(plan, catalog); problem == "" {
		t.Fatal("hidden side effect admitted")
	}
	if chatProgramFingerprint(M{"tool_id": "read", "arguments": M{"b": 2, "a": 1}}) != chatProgramFingerprint(M{"tool_id": "read", "arguments": M{"a": 1, "b": 2}}) {
		t.Fatal("unstable ledger key")
	}
}

func TestChatProgramWorkflowAvoidsIntermediateLLMReviews(t *testing.T) {
	s := testServer(t)
	planning, final, checks := 0, 0, 0
	unwanted := func(input M) any {
		checks++
		if !boolean(input, "completion_review") {
			t.Error("read-only script triggered an intermediate review")
		}
		return M{"allowed": true, "valid": true, "faithful": true, "require_review": false, "reason": "Synthetic", "issues": []string{}}
	}
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Каталог получен инструментом"}}
		}
		planning++
		return syntheticChatProgram()
	}, unwanted, unwanted, unwanted, unwanted)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи установленные плагины"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 40)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 1 || final != 1 || checks != 1 {
		t.Fatal("batch did not complete with one final completion review", row["status"], row["error"], planning, final, checks)
	}
	policyJob(t, s, func(q *request) {
		calls := q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"])
		if num(calls, "n") != 1 {
			t.Fatal("tool was repeated", calls)
		}
	})
}

func TestChatProgramResumesAfterPreparation(t *testing.T) {
	s := testServer(t)
	planning, final, reviews := 0, 0, 0
	check := func(input M) any {
		reviews++
		if !boolean(input, "completion_review") {
			t.Error("read-only preparation triggered an unrelated review")
		}
		return M{"allowed": true, "faithful": true, "valid": true, "require_review": false, "issues": []string{}}
	}
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Каталог прочитан.", "completion": M{"status": "achieved", "basis": "Каталог получен"}}
		}
		planning++
		if planning == 1 {
			return M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.search", "arguments": M{"query": "synthetic preparation"}}}}
		}
		return syntheticChatProgram()
	}, check, check, check, check)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай каталог возможностей после поиска подходящей методики"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 40)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 2 || final != 1 || reviews != 1 {
		t.Fatal("preparation changed batch execution or completion review count", row["status"], planning, final, reviews)
	}
}

func TestChatProgramCorrectionAndRestartNeverRepeatApprovedWrite(t *testing.T) {
	s := testServer(t)
	plan := syntheticChatProgram()
	plan["understanding"] = M{"goal": "Создать учебную задачу", "completion_criteria": []string{"Задача создана один раз"}, "scope": []string{"Одна учебная задача"}}
	plan["plan"], plan["current_step"] = []string{"Создать учебную задачу"}, "Создать учебную задачу"
	plan["program"] = `const task=await tools.call("core.create_task",{title:"Synthetic batch task"}); assert(false,"synthetic failure after write");return task;`
	plan["assertions"] = []string{"typeof task.id==='string'"}
	plan["declarations"] = []M{{"step_id": "write", "tool_id": "core.create_task", "side_effects": true, "expected_result": "Учебная задача", "max_calls": 1, "require_review": true}}
	planning, corrections, policies, final := 0, 0, 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			final++
			return M{"action": "answer", "answer": "Учебная задача создана.", "completion": M{"status": "achieved", "basis": "Создание подтверждено леджером"}}
		}
		if len(obj(input, "program_error")) > 0 {
			corrections++
			fixed := workflowClone(plan)
			fixed["program"] = `const task=await tools.call("core.create_task",{title:"Synthetic batch task"});assert(task.id,"created id");return task;`
			return fixed
		}
		planning++
		return workflowClone(plan)
	}, func(M) any {
		policies++
		return M{"allowed": true, "require_review": true, "reason": "Учебное действие разрешено после согласования"}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай учебную задачу после моего подтверждения"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	var review M
	policyJob(t, s, func(q *request) {
		review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title='Synthetic batch task'`), "n") != 0 {
			t.Fatal("write ran before approval")
		}
	})
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
	chatProgramVMs.Lock()
	clear(chatProgramVMs.items)
	chatProgramVMs.Unlock()
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 1 || corrections != 1 || policies != 1 || final != 1 {
		t.Fatal(row["status"], row["error"], planning, corrections, policies, final)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM tasks WHERE title='Synthetic batch task'`), "n") != 1 {
			t.Fatal("approved write was repeated or lost")
		}
	})
}

func TestChatProgramReplayPreservesSharedObjectIdentity(t *testing.T) {
	code := `const a={value:1};const b=a;await tools.call("synthetic.read",{});b.value=2;assert(a===b,"shared identity");return a;`
	first, err := chatProgramRun(context.Background(), code, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	last, err := chatProgramRun(context.Background(), code, M{}, chatProgramRestartState(first), M{}, "fixed", time.Second)
	if err != nil || num(obj(last, "value"), "value") != 2 {
		t.Fatal(last, err)
	}
}

// Discard the optional in-process VM while preserving only durable JSON.
func chatProgramRestartState(out M) M {
	state := workflowClone(obj(out, "checkpoint"))
	chatProgramVMs.Lock()
	delete(chatProgramVMs.items, str(state, "cache_token"))
	chatProgramVMs.Unlock()
	delete(state, "cache_token")
	return state
}

func TestChatProgramNativeScopesClosuresAndNestedAwait(t *testing.T) {
	code := `class Counter {constructor(){this.value=0;} add(n){this.value+=n;}}
 const counter=new Counter();
 const add=(()=>n=>counter.add(n))();
 async function read(id) {const local=id;try{return (await tools.call("synthetic.read",{id:local})).value;}finally{log("read",local);}}
 const result=await read(await read(1));
 {const result=99;add(result);}
 add(result);return {total:counter.value};`
	state := M{"version": 2, "history": []M{}}
	var resume any
	for index := 0; index < 3; index++ {
		out, err := chatProgramRun(context.Background(), code, M{}, state, resume, "fixed", time.Second, []string{"counter.value===102"})
		if err != nil {
			t.Fatal(err)
		}
		if index < 2 {
			if out["kind"] != "call" {
				t.Fatal(out)
			}
			calls := workflowRecords(obj(out, "value")["calls"])
			if num(obj(calls[0], "arguments"), "id") != float64(index+1) {
				t.Fatal("scope or nested await was changed", out)
			}
			state = chatProgramRestartState(out)
			resume = M{"value": index + 2}
		} else if num(obj(out, "value"), "total") != 102 {
			t.Fatal(out)
		}
	}
}

func TestChatProgramReplayRetainsEachRefreshResult(t *testing.T) {
	code := `const first=await tools.call("synthetic.read",{id:1},{refresh:true});
 const second=await tools.call("synthetic.read",{id:1},{refresh:true});
 await tools.call("synthetic.read",{sum:first.value+second.value});return [first.value,second.value];`
	state := M{"version": 2, "history": []M{}}
	var resume any
	for index := 0; index < 4; index++ {
		out, err := chatProgramRun(context.Background(), code, M{}, state, resume, "fixed", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if index == 2 {
			calls := workflowRecords(obj(out, "value")["calls"])
			if num(obj(calls[0], "arguments"), "sum") != 30 {
				t.Fatal("refresh results collapsed", out)
			}
		}
		if index == 3 {
			if hash(out["value"]) != hash([]int{10, 20}) {
				t.Fatal(out)
			}
			break
		}
		state = chatProgramRestartState(out)
		resume = M{"value": (index + 1) * 10}
	}
}

func TestChatProgramRejectsReplayDivergenceBeforeNewCall(t *testing.T) {
	code := `await tools.call("synthetic.read",{id:1});return 1;`
	first, err := chatProgramRun(context.Background(), code, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	state := chatProgramRestartState(first)
	calls := workflowRecords(obj(state, "pending")["calls"])
	obj(calls[0], "arguments")["id"] = 99
	obj(state, "pending")["calls"] = calls
	if _, err = chatProgramRun(context.Background(), code, M{}, state, M{}, "fixed", time.Second); err == nil || !strings.Contains(err.Error(), "replay diverged") {
		t.Fatal("divergent call accepted", err)
	}
}

func TestChatProgramCacheIsOptionalAndSingleUse(t *testing.T) {
	code := `const f=n=>n+1;const result=await tools.call("synthetic.read",{});return f(result.value);`
	first, err := chatProgramRun(context.Background(), code, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	state := workflowClone(obj(first, "checkpoint"))
	token := str(state, "cache_token")
	chatProgramVMs.Lock()
	cached := chatProgramVMs.items[token] != nil
	chatProgramVMs.Unlock()
	if !cached {
		t.Fatal("live VM not cached")
	}
	for i := 0; i < 2; i++ {
		out, err := chatProgramRun(context.Background(), code, M{}, state, M{"value": 2}, "fixed", time.Second)
		if err != nil || num(out, "value") != 3 {
			t.Fatal("cached execution and transaction replay differ", out, err)
		}
	}
	chatProgramVMs.Lock()
	retained := chatProgramVMs.items[token] != nil
	chatProgramVMs.Unlock()
	if retained {
		t.Fatal("consumed VM token reused")
	}
}

func TestChatProgramReplayPreservesPromiseScheduling(t *testing.T) {
	code := `const a=tools.call("synthetic.read",{id:1}).then(async x=>tools.call("synthetic.read",{id:x.value}));
 const b=tools.call("synthetic.read",{id:2});
 return await Promise.all([a,b]);`
	state := M{"version": 2, "history": []M{}}
	var resume any
	for index, id := range []int{1, 2, 3} {
		out, err := chatProgramRun(context.Background(), code, M{}, state, resume, "fixed", time.Second)
		if err != nil {
			t.Fatal(err)
		}
		calls := workflowRecords(obj(out, "value")["calls"])
		if num(obj(calls[0], "arguments"), "id") != float64(id) {
			t.Fatal("promise scheduling changed", out)
		}
		state = chatProgramRestartState(out)
		resume = M{"value": index + 3}
	}
	out, err := chatProgramRun(context.Background(), code, M{}, state, resume, "fixed", time.Second)
	if err != nil || out["kind"] != "done" {
		t.Fatal(out, err)
	}
}
