package server

import "testing"

func TestChatSessionAttemptsAreDecidedFromCommittedResults(t *testing.T) {
	const search = "core.memory.search"
	empty := M{"tool_id": search, "status": "COMPLETED", "arguments": M{"query": "учебная запись"}, "result": M{"items": []M{}}}
	empty["call_id"] = "2-0"
	found := M{"call_id": "1-0", "tool_id": search, "status": "COMPLETED",
		"arguments": M{"query": "учебный каталог"}, "result": M{"items": []M{{"title": "Учебная запись"}}}}
	refused := func(id string) M { return M{"call_id": id, "tool_id": search, "status": "invalid_call"} }
	observations := []M{found, empty, refused("3-0"), refused("4-0")}
	if chatSessionNeedsFinalAnswer(M{"round": 3}, observations[:3]) {
		t.Fatal("two corrective rounds must still allow another proposal")
	}
	if !chatSessionNeedsFinalAnswer(M{"round": 4}, observations) {
		t.Fatal("three rounds without new data must reserve a text-only round")
	}
	if chatSessionNeedsFinalAnswer(M{"round": 4, "retry_start_round": 4}, observations) {
		t.Fatal("the current user update must get its own attempt budget")
	}

	duplicate := M{"tool_id": search, "arguments": M{"query": "учебная запись"}}
	page := M{"tool_id": search, "arguments": M{"query": "учебный каталог", "offset": 20}}
	samePage := workflowClone(page)
	chatLimitSessionAttempts([]M{duplicate, page, samePage}, observations, 0)
	if str(duplicate, "argument_error") == "" || str(samePage, "argument_error") == "" || str(page, "argument_error") != "" {
		t.Fatal("the kernel must reject repeated calls and allow a new page once")
	}
	afterUpdate := M{"tool_id": search, "arguments": duplicate["arguments"]}
	chatLimitSessionAttempts([]M{afterUpdate}, observations, 4)
	if str(afterUpdate, "argument_error") != "" {
		t.Fatal("a new user update must permit a fresh read")
	}

	args := M{"context_id": newID(), "context_revision": 2}
	failedCheck := M{"call_id": "2-0", "tool_id": "synthetic:check", "arguments": args, "status": "COMPLETED",
		"refreshes_reads": true, "result": M{"ok": false, "context_ref": M{"id": args["context_id"], "revision": 2}}}
	changedCheck := workflowClone(failedCheck)
	obj(obj(changedCheck, "result"), "context_ref")["previous_revision"] = 1
	stalled := []M{found, failedCheck, refused("3-0"), refused("4-0")}
	if !chatSessionNeedsFinalAnswer(M{"round": 4}, stalled) || !chatSessionMadeProgress(changedCheck) {
		t.Fatal("a negative result must stall unless it committed a new revision")
	}
	retry := pick(failedCheck, "tool_id", "arguments")
	chatLimitSessionAttempts([]M{retry}, stalled, 0)
	if str(retry, "argument_error") == "" {
		t.Fatal("an unchanged negative result must not authorize another identical attempt")
	}
}
