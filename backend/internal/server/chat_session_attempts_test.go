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
func TestChatSessionFullDraftPreviewEndsTheTurn(t *testing.T) {
	catalog := []M{{"id": "example:render", "preview_format": "pages", "preview_export_tool": "export"}}
	preview := M{
		"call_id": "4-0", "tool_id": "example:render", "status": "COMPLETED",
		"arguments": M{"resource_id": newID()},
		"result":    M{"preview_id": newID(), "pages": []M{{"position": 0}}},
	}
	if !chatSessionRenderedDraft(catalog, []M{preview}, 0) {
		t.Fatal("a confirmed full preview should send the model to its final answer")
	}
	if chatSessionRenderedDraft(catalog, []M{preview}, 4) {
		t.Fatal("a preview from before the user's latest update must not end the turn")
	}
	page := workflowClone(preview)
	obj(page, "arguments")["slide_number"] = 1
	if chatSessionRenderedDraft(catalog, []M{page}, 0) {
		t.Fatal("the user can request several selected pages")
	}
	page["arguments"] = preview["arguments"]
	obj(page, "result")["pages"] = []M{}
	if chatSessionRenderedDraft(catalog, []M{page}, 0) {
		t.Fatal("a completed call without images is not a preview")
	}
}

func TestChatSessionDraftKeepsItsRendererAndCannotBeReadAsAFile(t *testing.T) {
	resource := newID()
	catalog := []M{
		{"id": "example:render", "preview_format": "pages", "preview_export_tool": "export",
			"input_schema": M{"required": []string{"resource_id"}}},
		{"id": "example:inspect", "input_schema": M{"required": []string{"resource_id", "slide_number"}},
			"output_schema": M{"properties": M{"ok": M{"type": "boolean"}}}},
		{"id": "other:render", "preview_format": "pages", "preview_export_tool": "export",
			"input_schema": M{"required": []string{"resource_id"}}},
	}
	create := M{"status": "COMPLETED", "tool_id": "example:create",
		"result": M{"resource_id": resource, "status": "draft", "slides_count": 1}}
	preview := M{"status": "COMPLETED", "tool_id": "example:render",
		"arguments": M{"resource_id": newID()}, "result": M{"preview_id": newID(), "pages": []M{{"position": 0}}}}
	draft := chatSessionUnshownDraft(catalog, []M{create, preview})
	if str(draft, "preview_tool_id") != "example:render" || str(draft, "resource_id") != resource {
		t.Fatal("a different preview or renderer must not replace the draft", draft)
	}
	if chatDraftArgumentProblem(M{"tool_resources": []M{draft}}, M{"file_id": resource}, "example:read") == "" {
		t.Fatal("a draft ID must be rejected as a file input")
	}
	obj(preview, "arguments")["resource_id"] = resource
	if chatDraftArgumentProblem(M{"tool_resources": []M{draft}}, obj(preview, "arguments"), "example:render") == "" {
		t.Fatal("the draft must be inspected before rendering")
	}
	inspect := M{"status": "COMPLETED", "tool_id": "example:inspect",
		"arguments": M{"resource_id": resource, "slide_number": 1}, "result": M{"ok": false}}
	checked := chatSessionUnshownDraft(catalog, []M{create, inspect})
	if chatDraftArgumentProblem(M{"tool_resources": []M{checked}}, obj(preview, "arguments"), "example:render") != "" {
		t.Fatal("remaining layout errors must not block rendering after inspection")
	}
	if chatSessionUnshownDraft(catalog, []M{create, preview}) != nil {
		t.Fatal("the actual preview completes the display")
	}
	edit := M{"status": "COMPLETED", "arguments": M{"resource_id": resource}, "result": M{"inspection_required": true}}
	if chatSessionUnshownDraft(catalog, []M{create, preview, edit}) == nil {
		t.Fatal("a preview older than the last edit must not complete the display")
	}
}
