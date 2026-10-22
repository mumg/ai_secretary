package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkflowPromptDiscoversObjectActionRules(t *testing.T) {
	s := testServer(t)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result", "action": M{
		"id": "synthetic_publish", "label": "Synthetic publication",
		"checks": []M{{"path": "original.approved", "operator": "equals", "value": true}},
	}}
	id := workflowTestDefinition(t, s, g)
	proposed := workflowDecode(workflowMap(g))
	obj(proposed.Nodes[0].Parameters, "action")["checks"] = []M{
		{"path": "original.approved", "operator": "equals", "value": true},
		{"path": "title", "operator": "contains", "value": "Synthetic committee"},
	}
	workflowPromptModel(t, s, func(body M) M {
		messages := workflowRecords(body["messages"])
		var input M
		check(json.Unmarshal([]byte(str(messages[len(messages)-1], "content")), &input))
		actions := workflowRecords(input["object_actions"])
		if len(actions) != 1 || actions[0]["id"] != "synthetic_publish" || actions[0]["label"] != "Synthetic publication" || actions[0]["node"] != "step-0" || len(workflowRecords(actions[0]["checks"])) != 1 {
			t.Error("existing trigger button and its rules were not discovered")
		}
		actual := workflowDecode(input["graph"])
		if len(actual.Actions) != 0 || obj(actual.Nodes[0].Parameters, "action")["id"] != "synthetic_publish" {
			t.Error("button must be discoverable despite empty legacy graph.actions")
		}
		if !strings.Contains(string(workflowJSON(messages)), "ALL checks must pass") || !strings.Contains(string(workflowJSON(messages)), "NEVER ask the user for technical action/node IDs") {
			t.Error("editor lacks object action applicability contract")
		}
		return M{"summary": "Предлагаю ограничить показ существующей кнопки по теме", "questions": []string{}, "graph": workflowMap(proposed)}
	})
	response := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/prompt", M{"revision": 2, "prompt": "Show the button only if the subject contains Synthetic committee"}, 200).(map[string]any))
	if response["ready"] != true || len(stringsArray(response["questions"])) != 0 {
		t.Fatal("complete visibility request unnecessarily requires clarification", response["issues"])
	}
	call(t, s, "PUT", "/api/v1/admin/workflows/"+id, M{"name": "Synthetic button rules", "revision": 2, "graph": response["graph"]}, 200)
	saved := M(call(t, s, "GET", "/api/v1/admin/workflows/"+id, nil, 200).(map[string]any))
	graph := workflowDecode(saved["draft"])
	actions := workflowGraphActions(graph)
	if len(graph.Nodes) != 2 || len(actions) != 1 || actions[0]["id"] != "synthetic_publish" || actions[0]["label"] != "Synthetic publication" || len(workflowRecords(actions[0]["checks"])) != 2 {
		t.Fatal("editing visibility replaced the button or processing graph")
	}
	for _, tc := range []struct {
		title          string
		approved, want bool
	}{
		{"Synthetic committee meeting", true, true},
		{"Other meeting", true, false},
		{"Synthetic committee meeting", false, false},
	} {
		env := M{"title": tc.title, "original": M{"approved": tc.approved}}
		if workflowActionApplicable(actions[0], env) != tc.want {
			t.Error("all existing and added applicability checks must pass", tc)
		}
	}
}
