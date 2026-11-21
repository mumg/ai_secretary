package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func chatWorkflowModel(t *testing.T, s *Server, respond func(M) any, policies ...func(M) any) {
	t.Helper()
	legacy := &chatLegacyAdapter{server: s}
	var callSequence atomic.Uint64
	var requests sync.Map
	var pendingDiscovery sync.Map
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			writeJSON(w, 200, M{"data": []M{{"id": "synthetic-chat-manager"}}})
			return
		}
		var body, input M
		check(json.NewDecoder(r.Body).Decode(&body))
		if body["stream"] != true {
			t.Error("chat workflow model must use streaming transport")
		}
		messages := workflowRecords(body["messages"])
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i]["role"] == "user" {
				check(json.Unmarshal([]byte(str(messages[i], "content")), &input))
				break
			}
		}
		_, raw := chatLegacyRawServers.Load(s)
		// Keep older scenario data while exercising the native wire protocol.
		native := !raw && input["catalog_size"] != nil
		var scheduled any
		if native {
			input["native_tool_declarations"] = body["tools"]
			observations := workflowRecords(input["observations"])
			for _, message := range messages {
				if message["role"] != "tool" {
					continue
				}
				var receipt M
				check(json.Unmarshal([]byte(str(message, "content")), &receipt))
				if request, ok := requests.Load(str(message, "tool_call_id")); ok {
					call := request.(M)
					if boolean(call, "fixture_discovery") {
						if answer, ok := pendingDiscovery.LoadAndDelete(str(message, "tool_call_id")); ok {
							scheduled = answer
						}
						continue
					}
					receipt["tool_id"], receipt["arguments"] = call["tool_id"], call["arguments"]
				}
				observations = append(observations, receipt)
			}
			input["observations"] = observations
		}
		var answer any
		if scheduled != nil {
			answer = scheduled
		} else if boolean(input, "skill_selection") {
			answer = M{"skill_ids": []string{}}
			if len(policies) > 5 && policies[5] != nil {
				answer = policies[5](input)
			}
		} else if boolean(input, "batch_achievement_review") {
			if len(policies) > 4 && policies[4] != nil {
				answer = policies[4](input)
			} else {
				checks := []M{}
				for _, achievement := range workflowRecords(input["achievements_to_verify"]) {
					checks = append(checks, M{"achievement_id": achievement["achievement_id"], "status": "met", "evidence": "Synthetic expected result is available"})
				}
				answer = M{"checks": checks}
			}
		} else if boolean(input, "delivery_checkpoint") && len(policies) > 3 && policies[3] != nil {
			answer = policies[3](input)
		} else if boolean(input, "delivery_checkpoint") {
			answer = M{"complete": false, "answer": "", "basis": "", "remaining": "Continue the controlled fixture"}
		} else if boolean(input, "completion_review") && len(policies) > 2 && policies[2] != nil {
			answer = policies[2](input)
		} else if boolean(input, "completion_review") {
			answer = M{"valid": true, "issues": []string{}}
		} else if boolean(input, "goal_review") && len(policies) > 1 && policies[1] != nil {
			answer = chatSyntheticPermissions(input, policies[1](input))
		} else if boolean(input, "goal_review") {
			answer = chatSyntheticPermissions(input, M{"faithful": true, "issues": []string{}})
		} else {
			answer = legacy.respond(input, respond)
		}
		// Existing workflow fixtures focus on execution rather than interpretation.
		// Supply generic model output for the new fields unless a test provides its
		// own interpretation (the intent tests always provide explicit values).
		if decision, ok := answer.(M); ok && decision["action"] != "prepare_skills" && decision["action"] != "plan" && (input["phase"] == "interpret" || input["phase"] == "revise" || input["phase"] == "execute") {
			if input["phase"] != "execute" {
				if decision["understanding"] == nil {
					decision["understanding"] = M{"goal": input["user_request"], "completion_criteria": []string{"Return the synthetic requested result"}, "scope": []string{"Only the synthetic user request"}}
				}
				if decision["plan"] == nil {
					decision["plan"] = []string{}
				}
				if decision["current_step"] == nil {
					decision["current_step"] = "Execute the selected synthetic action"
				}
			}
			if decision["action"] == "answer" && decision["completion"] == nil {
				decision["completion"] = M{"status": "achieved", "basis": "Synthetic result available"}
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if native {
			if decision, legacy := chatLegacyDecision(answer); legacy {
				planned := chatLegacyCalls(decision)
				discover := []M{}
				seen := stringSet{}
				if scheduled == nil && fixtureDeclaresChatTool(input, chatToolSearchID) && len(planned) <= chatBatchCallLimit {
					for _, call := range planned {
						id := str(call, "tool_id")
						if id != "" && !seen[id] && !fixtureDeclaresChatTool(input, id) {
							discover = append(discover, M{"tool_id": chatToolSearchID, "arguments": M{"query": id}, "fixture_discovery": true})
							seen[id] = true
						}
					}
				}
				// Domain fixtures specify their intended calls. Discover any missing
				// declarations before replaying that decision without a second callback.
				if len(discover) > 0 {
					planned = discover
				}
				calls := []M{}
				for i, call := range planned {
					id := fmt.Sprintf("fixture_%d", callSequence.Add(1))
					requests.Store(id, call)
					if len(discover) > 0 && i == len(planned)-1 {
						pendingDiscovery.Store(id, decision)
					}
					calls = append(calls, M{"index": i, "id": id, "type": "function", "function": M{
						"name": chatToolWireName(str(call, "tool_id")), "arguments": string(workflowJSON(obj(call, "arguments"))),
					}})
				}
				fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", workflowJSON(M{"choices": []M{{"delta": M{"tool_calls": calls}, "finish_reason": "tool_calls"}}}))
				return
			}
			if decision, ok := answer.(M); ok && decision["action"] == "answer" {
				answer = str(decision, "answer")
			}
		}
		content, ok := answer.(string)
		if !ok {
			content = string(workflowJSON(answer))
		}
		runes := []rune(content)
		for _, part := range []string{string(runes[:len(runes)/2]), string(runes[len(runes)/2:])} {
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": M{"content": part}}}}))
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-chat-manager", "context_length": 131072}}}, 200)
}

func fixtureDeclaresChatTool(input M, id string) bool {
	for _, tool := range workflowRecords(input["native_tool_declarations"]) {
		if obj(tool, "function")["name"] == chatToolWireName(id) {
			return true
		}
	}
	return false
}

func chatWorkflowTurn(t *testing.T, s *Server, session M, text string) M {
	t.Helper()
	turn := call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": text}, 202).(map[string]any)
	if !s.processChat(context.Background()) {
		t.Fatal("main chat request was not processed")
	}
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" {
		t.Fatal("main chat did not finish", result["status"], result["error"])
	}
	return result
}

// Synthetic goal reviews grant every flag quoted from the request unless a
// fixture states its own permissions; owner rules in fixtures require review.
func chatSyntheticPermissions(input M, answer any) any {
	review, ok := answer.(M)
	if !ok || review["permissions"] != nil {
		return answer
	}
	review["permissions"] = []M{}
	// A prefix of the request remains an exact quote within the 500-rune limit.
	if quote := strings.TrimSpace(string([]rune(str(input, "user_request"))[:min(500, len([]rune(str(input, "user_request"))))])); quote != "" {
		for _, flag := range chatPermissionIDs() {
			review["permissions"] = append(workflowRecords(review["permissions"]), M{"flag": flag, "quote": quote, "require_review": str(input, "owner_rules") != ""})
		}
	}
	return review
}
