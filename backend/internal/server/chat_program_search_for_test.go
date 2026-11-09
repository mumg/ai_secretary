package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestChatProgramSearchForUsesDeclaration(t *testing.T) {
	s := testServer(t)
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебный каталог прочитан.", "completion": M{"status": "achieved", "basis": "Actual catalog returned"}}
		}
		p := syntheticDiscoveredProgram(false)
		p["program"] = strings.Replace(str(p, "program"), `tools.search("возможности приложения",{step_id:"search"})`, `tools.searchFor("discovered",{step_id:"search"})`, 1)
		return p
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи возможности приложения"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal("declared search failed", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 2 {
			t.Fatal("search helper bypassed or duplicated tool calls")
		}
	})
}

func TestChatProgramSingleDynamicSearchUsesDeclaration(t *testing.T) {
	code := `const found=await tools.searchFor("search",{step_id:"search"}); return found;`
	out, err := chatProgramRun(context.Background(), code, M{"tool_queries": M{"preview": "synthetic declared query"}}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	batch := obj(out, "value")
	calls := workflowRecords(batch["calls"])
	if len(calls) != 1 || str(obj(calls[0], "arguments"), "query") != "synthetic declared query" || str(obj(calls[0], "options"), "step_id") != "search" {
		t.Fatal("single dynamic search drifted from declaration", out)
	}
}

func TestChatProgramRepeatedDynamicQuerySharesSearch(t *testing.T) {
	queries := M{}
	for i := 0; i < 10; i++ {
		queries[fmt.Sprintf("preview_%d", i)] = "synthetic preview"
	}
	for _, code := range []string{
		`const found=await tools.searchFor("find_preview",{step_id:"find_preview"});return found;`,
		`const found=await tools.search("different query",{step_id:"find_preview"});return found;`,
	} {
		out, err := chatProgramRun(context.Background(), code, M{"tool_queries": queries}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
		if err != nil {
			t.Fatal("identical dynamic queries were treated as ambiguous", err)
		}
		calls := workflowRecords(obj(out, "value")["calls"])
		if len(calls) != 1 || str(obj(calls[0], "arguments"), "query") != "synthetic preview" || str(obj(calls[0], "options"), "step_id") != "find_preview" {
			t.Fatal("shared search changed query or declaration", out)
		}
	}
	input := M{"tool_queries": M{"preview": "synthetic preview", "export": "synthetic export"}}
	if _, err := chatProgramRun(context.Background(), `return await tools.searchFor("search",{step_id:"search"});`, input, M{}, nil, "fixed", time.Second); err == nil {
		t.Fatal("distinct dynamic queries were silently guessed")
	}
	out, err := chatProgramRun(context.Background(), `return await tools.searchFor("preview",{step_id:"search"});`, input, M{}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if str(obj(workflowRecords(obj(out, "value")["calls"])[0], "arguments"), "query") != "synthetic preview" {
		t.Fatal("explicit dynamic selector failed", out)
	}
}

func TestChatProgramRedundantSelectorsKeepTrustedContracts(t *testing.T) {
	p := M{"declarations": []M{{"step_id": "search", "tool_id": "core.tools.search", "tool_query": "synthetic query"}, {"step_id": "render", "tool_id": "synthetic.guessed", "tool_query": "synthetic preview"}}}
	normalized := chatProgramNormalizeSelectors(p, []M{{"id": "core.tools.search"}})
	ds := workflowRecords(normalized["declarations"])
	if str(ds[0], "tool_id") != "core.tools.search" || str(ds[0], "tool_query") != "" || str(ds[1], "tool_id") != "" || str(ds[1], "tool_query") != "synthetic preview" {
		t.Fatal("normalization trusted a guessed ID or lost a known contract", normalized)
	}
	if str(workflowRecords(p["declarations"])[1], "tool_id") != "synthetic.guessed" {
		t.Fatal("original decision mutated")
	}
}

func TestChatProgramGenerationRejectsMissingDynamicQuery(t *testing.T) {
	p := syntheticDiscoveredProgram(false)
	p["execution_step_id"] = "synthetic_batch"
	schema := generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState(), "tools": []M{{"id": "core.tools.search"}}})
	var definition M
	check(json.Unmarshal(schema, &definition))
	if problem := workflowSchemaProblem(definition, p); problem != "" {
		t.Fatal("valid discovery rejected", problem)
	}
	ds := workflowRecords(p["declarations"])
	delete(ds[1], "tool_query")
	p["declarations"] = ds
	if workflowSchemaProblem(definition, p) == "" {
		t.Fatal("generation permits a dynamic step without a query")
	}
}

func TestChatProgramLoadedResourceAliases(t *testing.T) {
	code := `const r=input.skill_resources[0]; assert(r.path==="assets/example.xml"&&r.text==="<mxfile/>","loaded template"); assert(r.result.text===r.text,"same resource"); assert(Object.isFrozen(r)&&Object.isFrozen(r.result),"immutable"); return {text:r.text,json:JSON.stringify(r)};`
	out, err := chatProgramRun(context.Background(), code, M{"skill_resources": []M{{"result": M{"path": "assets/example.xml", "text": "<mxfile/>", "next_offset": nil}}}}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	value := obj(out, "value")
	if str(value, "text") != "<mxfile/>" || strings.Count(str(value, "json"), "<mxfile/>") != 1 {
		t.Fatal("resource alias duplicated or lost template", out)
	}
}

func TestChatProgramStaticEffectsUseActualContract(t *testing.T) {
	p := M{"declarations": []M{{"step_id": "preview", "tool_id": "synthetic:preview", "side_effects": false}, {"step_id": "dynamic", "tool_id": "guessed:write", "tool_query": "synthetic discovery", "side_effects": false}}}
	normalized := chatProgramNormalizeSelectors(p, []M{{"id": "synthetic:preview", "side_effects": true}, {"id": "guessed:write", "side_effects": true}})
	declarations := workflowRecords(normalized["declarations"])
	if !boolean(declarations[0], "side_effects") {
		t.Fatal("actual static effect missing before policy", declarations)
	}
	if boolean(declarations[1], "side_effects") || str(declarations[1], "tool_id") != "" {
		t.Fatal("dynamic target was authorized before discovery", declarations)
	}
	if boolean(workflowRecords(p["declarations"])[0], "side_effects") {
		t.Fatal("original model decision mutated")
	}
}
