package server

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestJiraReadContractDescribesNestedIssue(t *testing.T) {
	raw, err := os.ReadFile("../../../plugins/jira/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var tools []M
	check(json.Unmarshal(raw, &tools))
	tool := chatProgramTool(tools, "jira_issue_get")
	schema := obj(tool, "output_schema")
	fields := structureProperty(schema, "issue", "custom_fields")
	if fields["type"] != "array" || structureProperty(fields, "*", "value")["type"] != "string" {
		t.Fatal("Jira read contract hides the actual custom field shape")
	}
	response := syntheticNestedIssue()
	issue := obj(response, "issue")
	issue["id"], issue["url"], issue["summary"] = "42", "https://jira.example.test/browse/DEMO-42", "Synthetic task"
	issue["description_truncated"], issue["custom_fields_truncated"], issue["attachments_truncated"] = false, false, false
	issue["attachments"] = []M{}
	customFields := workflowRecords(issue["custom_fields"])
	customFields[0]["value_truncated"] = false
	issue["custom_fields"] = customFields
	if problem := workflowSchemaProblem(schema, response); problem != "" {
		t.Fatal(problem)
	}
	if problem := workflowSchemaProblem(schema, M{"ok": false, "error": M{"message": "Synthetic unavailable source"}}); problem != "" {
		t.Fatal("error envelope lost compatibility", problem)
	}
	wrong := workflowClone(response)
	obj(wrong, "issue")["custom_fields"] = M{"Activity type": "Architecture"}
	if workflowSchemaProblem(schema, wrong) == "" || workflowSchemaProblem(schema, M{"ok": true}) == "" {
		t.Fatal("contract accepts the wrong success structure")
	}
}

func syntheticNestedIssue() M {
	return M{"ok": true, "issue": M{"key": "DEMO-42", "description": strings.Repeat("SYNTHETIC_PRIVATE_BODY", 1000), "custom_fields": []M{{"id": "customfield_1", "name": "Activity type", "value": "Architecture"}}}}
}

func structureProperty(shape M, names ...string) M {
	for _, name := range names {
		if name == "*" {
			shape = obj(shape, "items")
		} else {
			shape = obj(obj(shape, "properties"), name)
		}
	}
	return shape
}

func TestChatProgramStructureDescribesNestedResultsWithoutBodies(t *testing.T) {
	data := M{"value": M{"result": syntheticNestedIssue()}}
	row := M{"tool_id": "synthetic.issue_read", "status": "COMPLETED", "result": data, "artifact": M{"id": newID(), "revision": 1}}
	projected := chatProgramModelObservations([]M{row})[0]
	shape := obj(obj(projected, "result"), "structure")
	if structureProperty(shape, "value", "result", "issue", "custom_fields")["type"] != "array" || structureProperty(shape, "value", "result", "issue", "custom_fields", "*", "value")["type"] != "string" {
		t.Fatal("correction cannot locate the named custom field array", shape)
	}
	encoded := string(workflowJSON(projected))
	for _, secret := range []string{"SYNTHETIC_PRIVATE_BODY", "Architecture", "DEMO-42"} {
		if strings.Contains(encoded, secret) {
			t.Fatal("source values leaked through structure metadata", secret)
		}
	}
	ledger := chatProgramLedgerSummary(M{"read": M{"status": "COMPLETED", "result": data}})
	if hash(obj(obj(ledger, "read"), "result")["structure"]) != hash(shape) {
		t.Fatal("ledger and observation report different result shapes")
	}
	large := M{}
	for i := 0; i < 500; i++ {
		large[fmt.Sprintf("field_%03d", i)] = []any{data, nil, true, 4, "Hidden"}
	}
	boundedShape := chatProgramResultStructure(large)
	if len(workflowJSON(boundedShape)) > 6000 || !boolean(boundedShape, "truncated") {
		t.Fatal("wide structure is unbounded or hides truncation")
	}
	if hash(boundedShape) != hash(chatProgramResultStructure(large)) {
		t.Fatal("result shape is nondeterministic")
	}
}

func TestChatProgramNestedResultCorrectionReusesStoredRead(t *testing.T) {
	s := testServer(t)
	seedID := newID()
	plans, finals := 0, 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			finals++
			if str(obj(obj(input, "program_result"), "model_output"), "activity") != "Architecture" {
				t.Error("corrected script did not extract the existing field")
			}
			return M{"action": "answer", "answer": "Учебное поле прочитано.", "completion": M{"status": "achieved", "basis": "Named field extracted from stored result"}}
		}
		plans++
		code := fmt.Sprintf(`const saved=await tools.call("core.chat_context.read",{id:%q,revision:1,full:true},{step_id:"read"});`, seedID)
		if plans == 1 {
			code += `const issue=saved.value.result; assert(Array.isArray(issue.custom_fields),"custom fields missing"); return {};`
		} else {
			found := false
			for _, o := range workflowRecords(input["observations"]) {
				if o["tool_id"] == "core.chat_context.read" {
					shape := obj(obj(o, "result"), "structure")
					found = structureProperty(shape, "value", "result", "issue", "custom_fields", "*", "value")["type"] == "string"
				}
			}
			if !found || len(obj(input, "program_error")) == 0 {
				t.Error("correction lacks the actual nested result shape")
			}
			code += `const issue=saved.value.result.issue; const field=issue.custom_fields.find(f=>f.name==="Activity type"); assert(field && field.value,"field exists"); return {model_output:{activity:field.value}};`
		}
		p := syntheticChatProgram()
		p["program"], p["assertions"] = code, []string{"true"}
		if plans > 1 {
			p["assertions"] = []string{`field.value==="Architecture"`}
		}
		p["declarations"] = []M{{"step_id": "read", "tool_id": "core.chat_context.read", "side_effects": false, "expected_result": "Stored source returned", "max_calls": 1, "require_review": false}}
		return p
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Прочитай вид деятельности из учебного сохранённого результата"}, 202).(map[string]any))
	policyJob(t, s, func(q *request) {
		q.chatProgramStoreArtifact(turn, seedID, "Synthetic source", M{"kind": chatProgramArtifactKind, "result": syntheticNestedIssue()})
	})
	s.processChat(t.Context())
	failed := false
	for i := 0; i < 40 && !failed; i++ {
		pumpToolWorkflow(t, s, 1)
		policyJob(t, s, func(q *request) {
			failed = num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='program_error'`, turn["id"]), "n") > 0
		})
	}
	if !failed {
		t.Fatal("fixture did not reproduce the wrong root accessor")
	}
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 60)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 2 || finals != 1 {
		t.Fatal("nested result did not recover", row["status"], plans, finals)
	}
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, turn["id"]), "n") != 1 {
			t.Fatal("correction repeated the completed source read")
		}
	})
}

func TestChatProgramReservedBindingsExplainCorrections(t *testing.T) {
	for _, name := range []string{"assert", "tools", "input", "now", "log", "skip"} {
		for _, declaration := range []string{"const " + name + "=()=>true;", "var " + name + ";", "function " + name + "(){}"} {
			if _, err := chatProgramCompile(declaration + "return {};"); err == nil || !strings.Contains(err.Error(), "provided by the runtime") {
				t.Fatal("runtime binding collision has no actionable diagnostic", declaration, err)
			}
		}
	}
	if _, err := chatProgramCompile(`assert(true,"provided helper"); return {};`); err != nil {
		t.Fatal(err)
	}
}
