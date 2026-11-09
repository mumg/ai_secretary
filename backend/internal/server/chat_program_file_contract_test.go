package server

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestChatProgramFileContractAndPreviewAfterCorrection(t *testing.T) {
	for _, correction := range []bool{false, true} {
		t.Run(fmt.Sprint("correction=", correction), func(t *testing.T) {
			s := testServer(t)
			s.Config.DataDir = t.TempDir()
			// A strict raw plugin schema must still accept the transport response:
			// identifiers exist only after the host has saved the file/preview.
			raw := rewritePluginManifest(t, editorTestPackage(t), func(m M) {
				m["file_transport"], m["permissions"] = "binary", []string{pluginWorkflowExecute}
				editor := workflowRecords(m["editors"])[0]
				editor["extensions"], editor["media_type"] = []string{".drawio"}, "application/vnd.jgraph.mxfile"
				m["editors"] = []M{editor}
				m["tools"] = []pluginTool{
					{ID: "create", Name: "Synthetic diagram creation", Instructions: "Create the diagram", Version: 1, InputSchema: toolObject(M{"filename": M{"type": "string"}}, "filename"), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true, BinaryOutput: true},
					{ID: "preview", Name: "Synthetic diagram preview", Instructions: "Show the saved diagram", Version: 1, InputSchema: toolObject(M{"file_id": M{"type": "string", "format": "uuid"}}, "file_id"), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true, PreviewFormat: "pages"},
				}
			})
			plugin := uploadSourcePluginPackage(t, s, raw, 201)
			createID, previewID := str(plugin, "id")+":create", str(plugin, "id")+":preview"
			policyJob(t, s, func(q *request) {
				for _, id := range []string{createID, previewID} {
					schema := obj(chatProgramTool(q.toolCatalog(), id), "output_schema")
					field := "id"
					if id == previewID {
						field = "preview_id"
					}
					if obj(obj(schema, "properties"), field)["type"] != "string" || workflowValidateSchema(schema, M{}) {
						t.Fatal("model has no concrete host result contract", id, schema)
					}
				}
			})
			planning, final := 0, 0
			chatWorkflowProgramModel(t, s, func(input M) any {
				if boolean(input, "classification_only") {
					return M{"category": "tools"}
				}
				if boolean(input, "program_verified") {
					if !slicesContainsFile(workflowRecords(input["files"]), str(obj(obj(input, "program_result"), "model_output"), "file_id")) {
						t.Error("actual saved file absent from program inputs")
					}
					final++
					return M{"action": "answer", "answer": "Учебная диаграмма показана.", "completion": M{"status": "achieved", "basis": "File saved and preview rendered"}}
				}
				planning++
				if obj(obj(obj(chatProgramTool(workflowRecords(input["tools"]), createID), "output_schema"), "properties"), "id")["type"] != "string" {
					t.Error("planner input lost the final file contract")
				}
				if planning > 1 && (!correction || len(obj(input, "program_error")) == 0) {
					t.Error("unexpected replanning", input["program_error"])
				}
				p := syntheticChatProgram()
				p["understanding"] = M{"goal": "Create and show a synthetic diagram", "scope": []string{"Synthetic diagram"}, "completion_criteria": []string{"File saved", "Diagram shown"}}
				p["plan"], p["call_budget"] = []string{"Create diagram", "Show preview"}, 2
				p["declarations"] = []M{
					{"step_id": "create", "tool_id": createID, "side_effects": true, "expected_result": "Saved file", "max_calls": 1, "require_review": false},
					{"step_id": "preview", "tool_id": previewID, "side_effects": true, "expected_result": "Rendered preview", "max_calls": 1, "require_review": false},
				}
				field := "id"
				if correction && planning == 1 {
					field = "file_id"
				}
				p["program"] = fmt.Sprintf(`const saved=await tools.call(%q,{filename:"example.drawio"},{step_id:"create"}); assert(saved.%s,"Saved file identifier missing"); const preview=await tools.call(%q,{file_id:saved.id},{step_id:"preview"}); assert(preview.status==="rendered" && preview.preview_id && preview.pages.length>0,"Preview missing"); return {model_output:{file_id:saved.id,preview_id:preview.preview_id}};`, createID, field, previewID)
				p["assertions"] = []string{"true"}
				return p
			})
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Создай учебную диаграмму через " + createID + " и покажи её через " + previewID}, 202).(map[string]any))
			s.processChat(t.Context())
			pumpToolWorkflow(t, s, 40)
			step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
			if step["component"] != createID {
				t.Fatal("creation not scheduled", step)
			}
			body := M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"unexpected": true}, "binary_output": M{"data_base64": base64.StdEncoding.EncodeToString([]byte("<mxfile/>"))}}
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 422)
			body["result"] = M{}
			ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 200)
			chatProgramVMs.Lock()
			clear(chatProgramVMs.items)
			chatProgramVMs.Unlock()
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 60)
			step = obj(ragReaderInvoke(t, restarted, plugin, "workflow:component-claim", M{}, 200), "step")
			if step["component"] != previewID || !validUUID(str(obj(step, "parameters"), "file_id")) {
				t.Fatal("saved diagram not passed to preview", step)
			}
			ragReaderInvoke(t, restarted, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "pages", "pages": []M{{"key": "page-1", "position": 0, "title": "Учебная диаграмма", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(previewPNG("synthetic"))}}}}, 200)
			pumpToolWorkflow(t, restarted, 30)
			row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			wantPlanning := 1
			if correction {
				wantPlanning++
			}
			if row["status"] != "COMPLETED" || planning != wantPlanning || final != 1 {
				t.Fatal("file/preview program failed", row["status"], row["error"], planning, final)
			}
			policyJob(t, restarted, func(q *request) {
				for _, id := range []string{createID, previewID} {
					if num(q.one(`SELECT count(*) AS n FROM chat_activity WHERE request_id=$1 AND kind='tool' AND details->>'tool_id'=$2`, turn["id"], id), "n") != 1 {
						t.Error("tool repeated or skipped", id)
					}
				}
				if num(q.one(`SELECT count(*) AS n FROM plugin_files WHERE filename='example.drawio'`), "n") != 1 {
					t.Error("diagram recreated")
				}
			})
			previewGet(t, restarted, str(row, "session_id"))
		})
	}
}

func TestChatProgramDiscoveryDiagnostic(t *testing.T) {
	plan := syntheticDiscoveredProgram(false)
	p := M{"plan": plan}
	tool := M{"id": "synthetic:read", "side_effects": false}
	call := M{"tool_id": tool["id"], "options": M{"step_id": "discovered"}}
	query := str(workflowRecords(plan["declarations"])[1], "tool_query")
	chatProgramRememberSearch(p, "core.tools.search", M{"query": "другой запрос"}, M{"items": []M{tool}})
	problem := chatProgramCallProblem(p, call, tool)
	for _, required := range []string{query, "другой запрос", "tool_query", "discovered"} {
		if !strings.Contains(problem, required) {
			t.Fatal("missing actionable discovery mismatch", required, problem)
		}
	}
	if chatProgramDeclaration(p, call) != nil {
		t.Fatal("diagnostic bypassed receipt validation")
	}
	problem = chatProgramCallProblem(M{"plan": syntheticChatProgram()}, M{"tool_id": "core.tools.search", "options": M{"step_id": "search"}}, M{"id": "core.tools.search"})
	if !strings.Contains(problem, "core.tools.search") || !strings.Contains(problem, "max_calls") {
		t.Fatal("missing search declaration not explained", problem)
	}
}
