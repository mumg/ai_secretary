package server

import (
	"strings"
	"testing"
)

func TestDynamicChatOldPageRetainsOriginalCursor(t *testing.T) {
	args := M{"run_id": newID(), "offset": 8000, "limit": 8000}
	rows := []M{{"run_id": newID(), "tool_id": "core.execution.result", "arguments": args, "result": M{"text": strings.Repeat("Я", 8000), "total": 24000, "next_offset": 16000}}}
	for i := 0; i < 41; i++ {
		rows = append(rows, M{"tool_id": "core.context.refresh", "run_id": newID(), "result": M{}})
	}
	actual := chatModelObservations(rows)[0]
	result := obj(actual, "result")
	if num(obj(actual, "arguments"), "offset") != 8000 || num(result, "next_offset") != 16000 || num(result, "total") != 24000 || result["text"] != nil || result["stored_result_run_id"] != nil {
		t.Fatal("old page lost its original cursor or repeated its body", actual)
	}
	if str(obj(rows[0], "result"), "text") == "" {
		t.Fatal("presentation compaction mutated the stored result")
	}
}

func TestDynamicChatOwnerIdentityGroundsOnlyConfiguredAddresses(t *testing.T) {
	original := M{"query": "Учти меня", "user_identity": M{"names": []string{"Вымышленный Владелец"}, "addresses": []string{"owner@example.test"}}}
	if !toolEmailGrounded("owner@example.test", original, nil) || toolEmailGrounded("invented@example.test", original, nil) {
		t.Fatal("owner identity is ignored or authorizes unrelated addresses")
	}
}
