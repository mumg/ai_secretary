package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestChatToolPermissionDefaults(t *testing.T) {
	for _, tc := range []struct {
		tool M
		want string
	}{
		{M{"id": "core.chat_context.save", "side_effects": true}, chatPermissionNone},
		{M{"id": "core.chat_context.patch", "side_effects": true}, chatPermissionNone},
		{M{"id": "core.archive.search", "side_effects": false}, chatPermissionNone},
		{M{"id": "core.send_mail", "side_effects": true}, "send_mail"},
		{M{"id": "core.people.request", "side_effects": true}, "send_mail"},
		{M{"id": "core.calendar.event_create", "side_effects": true}, "calendar_write"},
		{M{"id": "core.create_task", "side_effects": true}, "task_write"},
		{M{"id": "core.memory.save", "side_effects": true}, "memory_write"},
		{M{"id": "core.processing.clear", "side_effects": true}, "app_admin"},
		{M{"id": "synthetic_office:create_presentation", "side_effects": true, "file_transport": "binary"}, chatPermissionNone},
		{M{"id": "synthetic_tracker:issue_create", "side_effects": true}, "external_write"},
		{M{"id": "synthetic_tracker:conference_create", "side_effects": true, "requires_permission": "calendar_write"}, "calendar_write"},
		{M{"id": "synthetic_office:export", "side_effects": true, "requires_permission": chatPermissionNone}, chatPermissionNone},
		{M{"id": "mcp:synthetic:write", "side_effects": true}, "external_write"},
		{M{"id": "function:11111111-2222-4333-8444-555555555555", "side_effects": true}, chatPermissionNone},
	} {
		if got := chatToolPermission(tc.tool); got != tc.want {
			t.Errorf("%s: permission %q, want %q", tc.tool["id"], got, tc.want)
		}
	}
}

func TestChatPermissionsComeOnlyFromUserWords(t *testing.T) {
	original := M{"query": "Подготовь учебную сводку и отправь её Ивану Примерову"}
	current := M{"user_updates": []M{{"text": "Ещё создай задачу на проверку", "at": "2026-11-09T10:00:00Z"}}}
	review := M{"faithful": true, "permissions": []M{
		{"flag": "send_mail", "quote": "отправь её  Ивану Примерову", "require_review": false},
		{"flag": "task_write", "quote": "создай задачу", "require_review": true},
		// Words from a synthetic mail body, not from the user.
		{"flag": "calendar_write", "quote": "перенеси встречу на пятницу", "require_review": false},
		{"flag": "unknown_flag", "quote": "отправь", "require_review": false},
	}}
	granted, rejected := chatGrantedPermissions(review, original, current)
	if len(obj(granted, "send_mail")) == 0 || !boolean(obj(granted, "task_write"), "require_review") {
		t.Fatal("user-quoted flags were not granted", granted)
	}
	if len(obj(granted, "calendar_write")) > 0 || !slices.Contains(rejected, "calendar_write") || len(obj(granted, "unknown_flag")) > 0 {
		t.Fatal("flag without the user's own words was granted", granted, rejected)
	}
}

func TestChatPermissionProblemChecksTheChatContextFlag(t *testing.T) {
	current := M{"user_updates": []M{}}
	agent := M{}
	tool := M{"id": "core.create_task", "side_effects": true, "requires_permission": "task_write"}
	problem, _ := chatPermissionProblem(agent, current, tool)
	if !strings.Contains(problem, "core.create_task") || !strings.Contains(problem, "task_write") {
		t.Fatal("denial does not name the tool and its flag", problem)
	}
	chatSetPermissions(agent, M{"permissions": []M{{"flag": "task_write", "quote": "создай задачу", "require_review": true}}}, M{"query": "Создай задачу"}, current, M{"goal": "Создать задачу"})
	if problem, review := chatPermissionProblem(agent, current, tool); problem != "" || !review {
		t.Fatal("granted flag did not allow the call with its review requirement", problem, review)
	}
	changed := M{"user_updates": []M{{"text": "Передумал", "at": "2026-11-09T11:00:00Z"}}}
	if problem, _ := chatPermissionProblem(agent, changed, tool); problem == "" {
		t.Fatal("flag survived a new user update without a new goal review")
	}
	chatResetPermissions(agent)
	if problem, _ := chatPermissionProblem(agent, current, tool); problem == "" || agent["goal_review_cache"] != nil {
		t.Fatal("replanning kept the old flags or the cached goal review")
	}
}

func TestChatGoalReviewContractListsEveryPermissionFlag(t *testing.T) {
	var contracts M
	check(json.Unmarshal(llmContracts, &contracts))
	schemas := obj(contracts, "schemas")
	if schemas["ChatToolPolicy"] != nil {
		t.Fatal("removed LLM policy contract is still declared")
	}
	flag := obj(obj(obj(obj(obj(obj(schemas, "ChatGoalReview"), "properties"), "permissions"), "items"), "properties"), "flag")
	if !slices.Equal(stringsArray(flag["enum"]), chatPermissionIDs()) {
		t.Fatal("goal review enum differs from the permission catalog", flag["enum"])
	}
}

// Regression: an internal working-context save needs no flag, so no reviewer
// can block it or demand an argument that the save schema does not declare.
func TestChatInternalSaveNeedsNoPermissionOrPolicyArgument(t *testing.T) {
	save := M{"id": "core.chat_context.save", "side_effects": true}
	if problem, review := chatPermissionProblem(M{}, M{}, save); problem != "" || review {
		t.Fatal("working-context save was gated", problem)
	}
	if strings.Contains(chatGoalReviewPrompt, "destination") {
		t.Fatal("goal review prompt carries tool argument formats")
	}
}
