package server

import (
	"encoding/json"
	"strings"
	"testing"
)

// Exercise the controller hooks, not just the debug emitter: missing calls in
// these paths caused runtime failures to appear only in the next LLM prompt.
func TestChatProgramDebugIncludesControllerOutcomes(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная диагностика скрипта", false)
	s.llmDebug.server = nil
	events, closeEvents := s.llmDebug.subscribe()
	defer closeEvents()
	read := func(kind string) M {
		t.Helper()
		select {
		case raw := <-events:
			var event M
			check(json.Unmarshal(raw, &event))
			if event["event"] != kind {
				t.Fatalf("expected %s, got %s", kind, event["event"])
			}
			return obj(event, "call")
		default:
			t.Fatalf("controller did not emit %s", kind)
			return nil
		}
	}
	policyJob(t, s, func(q *request) {
		program := M{"revision": "synthetic-revision", "plan": M{"program": "throw Error('Synthetic failure');", "execution_step_id": "synthetic_step"}, "ledger": M{}}
		q.chatProgramError(program, original, "program", "Synthetic failure", nil)
		failure := read("program_error")
		if failure["status"] != "FAILED" || failure["phase"] != "execution" || obj(failure, "error")["message"] != "Synthetic failure" || failure["request_id"] != original["id"] || failure["execution_step_id"] != "synthetic_step" {
			t.Fatal("execution failure lost its identity or diagnostic")
		}
		decision := M{"program": "return missing;", "assertions": []string{"missing.ok"}, "execution_step_id": "synthetic_step"}
		agent := M{}
		q.chatProgramRecordStaticRejection(decision, agent, original, "Synthetic undeclared assertion")
		rejected := read("program_error")
		if rejected["status"] != "REJECTED" || rejected["phase"] != "validation" || rejected["program"] != decision["program"] || rejected["id"] == failure["id"] {
			t.Fatal("preflight rejection was lost or overwrote an execution failure")
		}
		q.chatProgramRecordError(program, original, "program", "Synthetic undeclared assertion", nil)
		select {
		case <-events:
			t.Fatal("rejected correction was incorrectly attached to the old executed program")
		default:
		}
		if !q.chatProgramRecordInvalidResponse(&llmFailure{message: "Synthetic incomplete JSON", invalidDecision: M{"unparsed_response": `{"program":"`}}, agent, original) {
			t.Fatal("malformed response was not handled")
		}
		if read("program_error")["phase"] != "validation" {
			t.Fatal("malformed response was shown as executed")
		}
		value := M{"body": strings.Repeat("Synthetic data. ", 20000)}
		frame := M{"id": newID(), "program_key": "synthetic-call", "tool_id": "synthetic:read", "output_schema": M{"type": "object"}}
		q.chatProgramObserve(M{"program": program}, frame, M{"status": "COMPLETED", "result": value, "artifact": M{"id": newID()}}, original)
		returned := read("program_tool_result")
		if returned["status"] != "COMPLETED" || hash(returned["result"]) != hash(value) || obj(obj(program, "ledger"), "synthetic-call")["result"] != nil {
			t.Fatal("debug result was truncated along with the durable ledger")
		}
		q.chatProgramObserve(M{"program": program}, frame, M{"status": "FAILED", "errors": []M{{"error": "Synthetic tool failure"}}}, original)
		if failed := read("program_tool_result"); failed["status"] != "FAILED" || !strings.Contains(string(workflowJSON(failed["error"])), "Synthetic tool failure") {
			t.Fatal("tool failure omitted from live debugger")
		}
	})
}
