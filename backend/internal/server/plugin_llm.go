package server

import (
	"encoding/json"
	"strings"
)

// Plugins own their prompts and workflows. The host only authorizes the call,
// uses the configured model and records it in the normal LLM history.
func (s *Server) pluginLLMRoutes() {
	s.route("POST /api/v1/plugins/{plugin}/llm:analyze", true, func(q *request) any {
		plugin, raw := q.signedPlugin(pluginLLMAnalyze)
		var body struct {
			System      string `json:"system"`
			Input       string `json:"input"`
			Subject     string `json:"subject"`
			RequestType string `json:"request_type"`
			RunID       string `json:"run_id"`
			LeaseToken  string `json:"lease_token"`
			Step        string `json:"step"`
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil || json.Unmarshal(raw, &body) != nil ||
			len(fields) > 7 || !pluginLLMFieldsValid(fields) || strings.TrimSpace(body.Input) == "" ||
			len(body.Input) > 4<<20 || len(body.System) > 16<<10 ||
			len(body.Subject) > 500 || !pluginMetricName.MatchString(body.RequestType) {
			fail(422, "Invalid plugin LLM request")
		}
		purpose := "plugin_" + body.RequestType
		if declared, ok := obj(plugin, "package_manifest")["analysis_types"].([]any); ok && len(declared) > 0 {
			found := false
			for _, raw := range declared {
				item, ok := raw.(map[string]any)
				if ok && str(M(item), "id") == body.RequestType {
					found = true
					break
				}
			}
			if !found {
				fail(422, "Plugin analysis type is not declared")
			}
			purpose = "plugin:" + str(plugin, "package_id") + ":" + body.RequestType
		}
		var scope *AnalysisScope
		if body.RunID == "" && (body.LeaseToken != "" || body.Step != "") {
			fail(422, "Workflow run is required")
		}
		if str(obj(plugin, "package_manifest"), "kind") == "workflow" && body.RunID == "" {
			fail(422, "Workflow analysis requires a leased run")
		}
		if body.RunID != "" {
			q.workflowOwned(plugin, M{"run_id": body.RunID, "lease_token": body.LeaseToken})
			if !pluginMetricName.MatchString(body.Step) {
				fail(422, "Invalid workflow step")
			}
			scope = &AnalysisScope{ID: body.RunID, Key: body.Step}
		}
		answer, err := q.analysisValue(AnalysisRequest{Scope: scope, Prompt: body.System, Input: M{"subject": body.Subject, "content": body.Input}, Schema: "", Stream: AnalysisStream{Emit: nil}, Purpose: AnalysisPurpose(purpose)})
		if err != nil {
			panic(err)
		}
		return M{"answer": answer["answer"]}
	})
}

func pluginLLMFieldsValid(fields map[string]json.RawMessage) bool {
	for key := range fields {
		if key != "system" && key != "input" && key != "subject" && key != "request_type" && key != "run_id" && key != "lease_token" && key != "step" {
			return false
		}
	}
	return true
}
