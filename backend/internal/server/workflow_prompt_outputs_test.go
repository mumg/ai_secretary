package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkflowPromptOutputRepair(t *testing.T) {
	s := testServer(t)
	sourceID := workflowChatWiki(t, s)
	original := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, original)
	g := workflowLinear([]string{"core.trigger", "core.condition", "core.javascript", "core.set", "core.confluence.publish", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	g.Nodes[1].Parameters = M{"path": "title", "operator": "contains", "value": "Synthetic committee"}
	g.Nodes[2].Parameters = M{"code": `context.page_title = new Date(envelope.date).toISOString().slice(0,10); context.body = envelope.original.summary; return context;`}
	g.Nodes[3].Parameters = M{"values": M{"title": "=context.page_title"}}
	g.Nodes[4].Parameters = M{"plugin_id": sourceID, "parent_page_id": "42", "operation": "create"}
	g.Connections["step-1"]["main"] = append(g.Connections["step-1"]["main"], []workflowConnection{{Node: "step-5", Type: "main", Index: 0}})
	bad := workflowDecode(workflowMap(g))
	bad.Connections["step-5"] = map[string][][]workflowConnection{"main": {{{Node: "step-3", Type: "main", Index: 0}}}}
	calls := 0
	workflowPromptModel(t, s, func(body M) M {
		calls++
		messages := workflowRecords(body["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		for _, c := range workflowRecords(input["components"]) {
			if c["id"] == "core.finish" && len(stringsArray(c["outputs"])) != 0 {
				t.Error("finish catalog advertises nonexistent outputs")
			}
		}
		if calls == 1 {
			return M{"summary": "Добавил публикацию", "questions": []string{}, "graph": workflowMap(bad)}
		}
		errors := stringsArray(input["validation_errors"])
		if len(errors) == 0 || !strings.Contains(errors[0], "core.finish") || !strings.Contains(errors[0], "0") || input["proposed_graph"] == nil {
			t.Error("repair lacks actionable diagnostics", input["validation_errors"])
		}
		if str(input, "request") != "Prepare synthetic meeting publication" {
			t.Error("original intent lost")
		}
		return M{"summary": "Предлагаю публикацию с датой результата UTC", "questions": []string{}, "graph": workflowMap(g)}
	})
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Prepare synthetic meeting publication", "revision": 2}, 200).(map[string]any))
	if calls != 2 || response["ready"] != true || len(response["issues"].([]any)) != 0 {
		t.Fatal("repair did not produce a valid proposal", calls, response)
	}
	actual := M(call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any))
	if num(actual, "draft_revision") != 2 || string(workflowJSON(actual["draft"])) != string(workflowJSON(workflowMap(original))) {
		t.Fatal("proposal changed draft before apply")
	}
}

func TestWorkflowPromptOutputRepairBounded(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	g.Connections["step-0"]["main"] = append(g.Connections["step-0"]["main"], []workflowConnection{{Node: "step-1", Type: "main", Index: 0}})
	calls := 0
	workflowPromptModel(t, s, func(M) M {
		calls++
		return M{"summary": "Добавил изменения", "questions": []string{}, "graph": workflowMap(g)}
	})
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"prompt": "Synthetic fan-out", "revision": 2}, 200).(map[string]any))
	if calls != 2 || response["ready"] != false || len(response["issues"].([]any)) == 0 || strings.Contains(str(response, "summary"), "Добавил") {
		t.Fatal("invalid proposal claimed success", calls, response)
	}
	if len(workflowDecode(response["graph"]).Connections["step-0"]["main"]) != 2 {
		t.Fatal("nonempty output was silently moved or discarded")
	}
}

func TestWorkflowPromptOutputNormalize(t *testing.T) {
	g := workflowLinear([]string{"core.trigger", "core.condition", "core.finish"})
	g.Connections["step-0"]["main"] = append(g.Connections["step-0"]["main"], []workflowConnection{}, []workflowConnection{})
	g.Connections["step-1"]["main"] = [][]workflowConnection{{}, {{Node: "step-2", Type: "main", Index: 0}}, {}}
	g.Connections["step-2"] = map[string][][]workflowConnection{"main": {{}}}
	clean := workflowPromptNormalize(g, 0)
	if len(clean.Connections["step-0"]["main"]) != 1 || len(clean.Connections["step-1"]["main"]) != 2 || len(clean.Connections["step-1"]["main"][0]) != 0 || len(clean.Connections["step-1"]["main"][1]) != 1 || clean.Connections["step-2"] != nil {
		t.Fatal("unused port normalization changed branches", clean)
	}
	loop := workflowLinear([]string{"core.trigger", "core.loop", "core.finish"})
	inner := workflowLinear([]string{"core.trigger", "core.finish"})
	inner.Connections["step-1"] = map[string][][]workflowConnection{"main": {{}}}
	loop.Nodes[1].Parameters = M{"body": workflowMap(inner)}
	normalized := workflowPromptNormalize(loop, 0)
	if workflowDecode(normalized.Nodes[1].Parameters["body"]).Connections["step-1"] != nil {
		t.Fatal("nested ports were not normalized")
	}
}
