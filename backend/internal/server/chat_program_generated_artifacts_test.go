package server

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestChatProgramGeneratedArtifactsSurvivePolicyCorrectionAndRestart(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	xml := `<mxfile><diagram name="Synthetic"><mxGraphModel><root><mxCell id="0"/></root></mxGraphModel></diagram></mxfile>`
	raw := rewritePluginManifest(t, editorTestPackage(t), func(m M) {
		m["file_transport"], m["permissions"] = "binary", []string{pluginWorkflowExecute}
		editor := workflowRecords(m["editors"])[0]
		editor["extensions"], editor["media_type"] = []string{".drawio"}, "application/vnd.jgraph.mxfile"
		m["editors"] = []M{editor}
		m["tools"] = []pluginTool{
			{ID: "create", Name: "Synthetic diagram creation", Instructions: "Create the synthetic diagram from XML", Version: 1, InputSchema: toolObject(M{"filename": M{"type": "string"}, "xml": M{"type": "string"}}, "filename", "xml"), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true, BinaryOutput: true},
			{ID: "preview", Name: "Synthetic diagram preview", Instructions: "Show the saved synthetic diagram", Version: 1, InputSchema: toolObject(M{"file_id": M{"type": "string", "format": "uuid"}}, "file_id"), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true, PreviewFormat: "pages"},
		}
	})
	plugin := uploadSourcePluginPackage(t, s, raw, 201)
	createID, previewID := str(plugin, "id")+":create", str(plugin, "id")+":preview"
	planning, policies := 0, 0
	var artifactID string
	chatWorkflowProgramModel(t, s, func(input M) any {
		if strings.Contains(string(workflowJSON(input)), "<mxfile>") {
			t.Error("generated XML was copied back into model context")
		}
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Учебная диаграмма показана.", "completion": M{"status": "achieved", "basis": "Saved file and preview"}}
		}
		planning++
		p := syntheticChatProgram()
		p["understanding"] = M{"goal": "Create and show a synthetic diagram", "scope": []string{"Synthetic diagram"}, "completion_criteria": []string{"File saved", "Preview shown"}}
		p["plan"], p["call_budget"] = []string{"Read saved XML", "Create file", "Find preview", "Show preview"}, 4
		p["declarations"] = []M{
			{"step_id": "read", "tool_id": "core.chat_context.read", "side_effects": false, "expected_result": "Original XML", "max_calls": 1, "require_review": false},
			{"step_id": "create", "tool_id": createID, "side_effects": true, "expected_result": "Saved file", "max_calls": 1, "require_review": false},
			{"step_id": "search", "tool_id": "core.tools.search", "side_effects": false, "expected_result": "Preview contract", "max_calls": 1, "require_review": false},
			{"step_id": "preview", "tool_id": "", "tool_query": previewID, "side_effects": true, "expected_result": "Preview shown", "max_calls": 1, "require_review": false},
		}
		p["program"] = fmt.Sprintf(`const ref=input.artifacts.diagram;
const data=await tools.call("core.chat_context.read",{id:ref.id,revision:ref.revision,path:ref.path,full:true},{step_id:"read"});
const file=await tools.call(%q,data.value,{step_id:"create"});
const found=await tools.search(%q,{step_id:"search"});
const tool=found.items.find(t=>t.id===%q); assert(tool,"preview contract");
const preview=await tools.call(tool.id,{file_id:file.id},{step_id:"preview"});
return {model_output:{file_id:file.id,preview_id:preview.preview_id}};`, createID, previewID, previewID)
		p["assertions"] = []string{"preview.status==='rendered'"}
		if planning == 1 {
			p["artifacts"] = []M{{"key": "diagram", "title": "Synthetic XML", "summary": "Diagram tool input", "value": M{"filename": "synthetic.drawio", "xml": xml}}}
		} else {
			ref := obj(obj(input, "program_artifacts"), "diagram")
			if !validUUID(str(ref, "id")) || num(ref, "revision") != 1 || len(obj(input, "program_error")) == 0 {
				t.Error("correction lost the persisted artifact", ref)
			}
			artifactID = str(ref, "id")
			p["program"] = "assert(true,\"synthetic policy correction\");\n" + str(p, "program")
		}
		return p
	}, func(input M) any {
		if strings.Contains(string(workflowJSON(input)), "<mxfile>") {
			t.Error("policy received a duplicate XML body")
		}
		if input["program"] != nil {
			policies++
			if len(workflowRecords(input["declarations"])) != 4 {
				t.Error("policy lost read/search/dynamic declarations")
			}
			for _, d := range workflowRecords(input["declarations"]) {
				if str(d, "step_id") == "preview" {
					if _, exists := d["tool_id"]; exists || d["tool_query"] != previewID {
						t.Error("policy received an ambiguous discovery selector", d)
					}
				}
			}
			if policies == 1 {
				return M{"allowed": false, "require_review": false, "reason": "Synthetic policy correction"}
			}
		}
		return M{"allowed": true, "require_review": false, "reason": "Requested synthetic diagram"}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Создай учебную диаграмму через " + createID + " и покажи через " + previewID}, 202).(map[string]any))
	s.processChat(t.Context())
	for i := 0; i < 40 && policies == 0; i++ {
		pumpToolWorkflow(t, s, 1)
	}
	// The rejection may be corrected and rechecked within the same step; the
	// restart below must still reuse the generated data without new planning.
	if policies < 1 || planning < 1 || planning > 2 || planning < policies {
		t.Fatal("did not stop at the pre-execution policy rejection", policies, planning)
	}
	chatProgramVMs.Lock()
	clear(chatProgramVMs.items)
	chatProgramVMs.Unlock()
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	step := obj(ragReaderInvoke(t, restarted, plugin, "workflow:component-claim", M{}, 200), "step")
	if step["component"] != createID || str(obj(step, "parameters"), "xml") != xml {
		t.Fatal("creation did not receive the original XML from memory", step["component"])
	}
	ragReaderInvoke(t, restarted, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "binary_output": M{"data_base64": base64.StdEncoding.EncodeToString([]byte(xml))}}, 200)
	pumpToolWorkflow(t, restarted, 60)
	step = obj(ragReaderInvoke(t, restarted, plugin, "workflow:component-claim", M{}, 200), "step")
	if step["component"] != previewID {
		t.Fatal("dynamic preview was not executed", step)
	}
	ragReaderInvoke(t, restarted, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "pages", "pages": []M{{"key": "page-1", "position": 0, "title": "Synthetic", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(previewPNG("synthetic"))}}}}, 200)
	pumpToolWorkflow(t, restarted, 30)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || planning != 2 || policies != 2 {
		t.Fatal("correction did not reuse generated data", row["status"], row["error"], planning, policies)
	}
	policyJob(t, restarted, func(q *request) {
		if str(obj(obj(q.chatContextRecord(artifactID, q.previewSession(turn), false), "value"), "result"), "xml") != xml {
			t.Fatal("generated source changed")
		}
		if num(q.one(`SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1 AND title='Synthetic XML'`, row["session_id"]), "n") != 1 {
			t.Fatal("generated artifact was duplicated")
		}
		for _, id := range []string{createID, previewID} {
			if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='result' AND details->>'tool_id'=$2`, turn["id"], id), "n") != 1 {
				t.Error("external call repeated", id)
			}
		}
	})
}

func TestChatProgramPolicySelectorsPreserveExecutionContract(t *testing.T) {
	plan := syntheticChatProgram()
	plan["declarations"] = []M{{"step_id": "preview", "tool_id": "", "tool_query": "synthetic diagram preview", "side_effects": true, "expected_result": "Preview shown", "max_calls": 1, "require_review": false}}
	if problem := chatProgramValidation(plan, nil); problem != "" {
		t.Fatal("canonical dynamic declaration rejected", problem)
	}
	before := hash(plan)
	declarations := chatProgramPolicyDeclarations(plan)
	if _, exists := declarations[0]["tool_id"]; exists || str(declarations[0], "tool_query") != "synthetic diagram preview" {
		t.Fatal("policy must see only the active selector", declarations)
	}
	if hash(plan) != before {
		t.Fatal("policy projection changed the executable plan")
	}
	for _, d := range []M{
		{"step_id": "preview", "tool_id": "synthetic.preview", "tool_query": "synthetic preview"},
		{"step_id": "preview", "tool_id": "", "tool_query": ""},
		{"step_id": "preview", "tool_id": "", "tool_query": "   "},
	} {
		plan["declarations"] = []M{d}
		if problem := chatProgramValidation(plan, nil); !strings.Contains(problem, "nonempty value") {
			t.Fatal("invalid selectors bypassed deterministic validation", d, problem)
		}
	}
	plan["declarations"] = []M{{"step_id": "static", "tool_id": "synthetic.preview", "tool_query": ""}}
	if _, exists := chatProgramPolicyDeclarations(plan)[0]["tool_query"]; exists {
		t.Fatal("static policy view retained an empty query")
	}
}

func TestChatProgramGeneratedArtifactWire(t *testing.T) {
	p := syntheticChatProgram()
	p["execution_step_id"] = "synthetic_batch"
	p["artifacts"] = []M{{"key": "diagram", "title": "Synthetic XML", "summary": "Input", "value": M{"xml": "<mxfile/>"}}}
	var schema M
	check(json.Unmarshal(generationSchema("ChatProgramPlan", M{"pipeline_phase": "execution", "execution_plan": syntheticChatExecutionState()}), &schema))
	if problem := workflowSchemaProblem(schema, p); problem != "" {
		t.Fatal("generated data cannot be expressed without embedding it in code", problem)
	}
}

func TestChatProgramGeneratedArtifactsPersistBeforeInvalidCode(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Сохрани учебный исходник", false)
	policyJob(t, s, func(q *request) {
		agent := M{"execution_plan": syntheticChatExecutionState()}
		plan := syntheticChatProgram()
		plan["execution_step_id"] = "synthetic_batch"
		plan["artifacts"] = []M{{"key": "diagram", "title": "Synthetic source", "summary": "Input", "value": M{"xml": "<mxfile/>"}}}
		plan["program"] = "const =;"
		if q.chatProgramAccept(plan, M{}, agent, original, original, q.toolCatalog()) == "" {
			t.Fatal("invalid script accepted")
		}
		ref := obj(obj(agent, "program_artifacts"), "diagram")
		if !validUUID(str(ref, "id")) || ref["path"] != "/result" {
			t.Fatal("invalid code discarded generated data", ref)
		}
		// Persist/reload the agent just as workflow state does across retries.
		agent = workflowClone(agent)
		plan["program"] = syntheticChatProgram()["program"]
		if problem := q.chatProgramAccept(plan, M{}, agent, original, original, q.toolCatalog()); problem != "" {
			t.Fatal(problem)
		}
		if str(obj(obj(agent, "program_artifacts"), "diagram"), "id") != str(ref, "id") {
			t.Fatal("repeated payload created a second artifact")
		}
		p := obj(agent, "program")
		if obj(p, "plan")["artifacts"] != nil || strings.Contains(string(workflowJSON(p)), "<mxfile") {
			t.Fatal("program state retained a duplicate payload")
		}
		if str(obj(obj(obj(p, "input"), "artifacts"), "diagram"), "id") != str(ref, "id") {
			t.Fatal("runtime did not receive the saved binding")
		}
		plan["artifacts"] = []M{{"key": "diagram", "title": "Synthetic source", "summary": "Changed", "value": M{"xml": "<mxfile changed='true'/>"}}}
		if problem := q.chatProgramAccept(plan, M{}, agent, original, original, q.toolCatalog()); !strings.Contains(problem, "already exists") {
			t.Fatal("correction silently replaced the original artifact", problem)
		}
		if num(q.one(`SELECT count(*) AS n FROM chat_context_items WHERE session_id=$1 AND title='Synthetic source'`, q.previewSession(original)), "n") != 1 {
			t.Fatal("artifact was duplicated")
		}
		if str(obj(obj(q.chatContextRecord(str(ref, "id"), q.previewSession(original), false), "value"), "result"), "xml") != "<mxfile/>" {
			t.Fatal("original payload was modified")
		}
	})
}
