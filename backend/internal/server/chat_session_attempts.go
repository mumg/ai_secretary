package server

import (
	"strconv"
	"strings"

	sessionchat "github.com/mumg/ai_secretary/backend/internal/chat"
)

func chatSessionCallRound(observation M) int {
	round, _, _ := strings.Cut(str(observation, "call_id"), "-")
	number, _ := strconv.Atoi(round)
	return number
}

func chatSessionNeedsFinalAnswer(state M, observations []M) bool {
	round, since := int(num(state, "round")), int(num(state, "retry_start_round"))
	progress := make(map[int]bool)
	for _, observation := range observations {
		if number := chatSessionCallRound(observation); number > since {
			progress[number] = progress[number] || chatSessionMadeProgress(observation)
		}
	}
	stalled := 0
	for number := round; number > since; number-- {
		madeProgress, observed := progress[number]
		if madeProgress || !observed {
			break
		}
		stalled++
	}
	return sessionchat.NeedsFinalAnswer(round-since, stalled)
}

func chatSessionMadeProgress(observation M) bool {
	if observation["status"] != "COMPLETED" {
		return false
	}
	result := obj(observation, "result")
	if result["ok"] == false {
		ref := obj(result, "context_ref")
		return num(ref, "previous_revision") > 0 && num(ref, "revision") > num(ref, "previous_revision")
	}
	switch str(observation, "tool_id") {
	case "core.memory.search", "core.chat_context.search", "core.chat_context.list", "core.archive.search", "core.tools.search",
		"core.knowledge.objects", "core.knowledge.list", "core.skills.search":
		return len(workflowRecords(result["items"])) > 0
	default:
		return true
	}
}

func chatSessionAttemptKey(call M) string {
	return hash(pick(call, "tool_id", "arguments"))
}

// An identical proposal is useful only after the underlying data may have
// changed. Results before that point remain in the journal for the model and
// the separate checks against repeated external effects.
func chatLimitSessionAttempts(calls, observations []M, since int) {
	seen := stringSet{}
	for i := len(observations) - 1; i >= 0; i-- {
		observation := observations[i]
		if chatSessionCallRound(observation) <= since || boolean(observation, "refreshes_reads") && chatSessionMadeProgress(observation) {
			break
		}
		switch str(observation, "status") {
		case "COMPLETED", "FAILED", "UNKNOWN":
			key := str(observation, "attempt_key")
			if key == "" {
				key = chatSessionAttemptKey(observation)
			}
			seen[key] = true
		}
	}
	for _, call := range calls {
		if str(call, "tool_id") == "" || str(call, "argument_error") != "" {
			continue
		}
		key := chatSessionAttemptKey(call)
		if seen[key] {
			call["argument_error"] = "Этот вызов уже обработан с теми же параметрами. Используй его сохранённый результат или выбери другое действие."
			continue
		}
		seen[key] = true
		call["attempt_key"] = key
	}
}

func chatSessionMayRefreshReads(tool M) bool {
	if boolean(tool, "side_effects") {
		return true
	}
	switch str(tool, "id") {
	case "core.execution.wait", "core.people.wait", "core.review":
		return true
	}
	return false
}
