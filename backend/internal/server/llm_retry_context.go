package server

import (
	"encoding/json"
	"strings"
)

// A gateway timeout is evidence that the previous model request exceeded the
// service's practical budget. Keep the new message intact and shorten only
// historical context on the next attempt.
func retryAfterModelTimeout(event M) bool {
	if num(event, "analysis_attempts") < 2 {
		return false
	}
	reason := str(event, "analysis_error")
	return strings.Contains(reason, "HTTP 504") || strings.Contains(reason, "Превышено время ожидания ответа модели")
}

func retryHistoryBytes(payload M) int {
	data, _ := json.Marshal(pick(payload, "previous_thread_summary", "previous_events_in_thread", "active_tasks_in_thread"))
	return len(data)
}

func threeQuarters(s string) string {
	runes := []rune(s)
	if len(runes) < 2 {
		return s
	}
	return bounded(s, max(1, len(runes)*3/4))
}

func reduceRetryHistoricalContext(payload M) (before, after int) {
	before = retryHistoryBytes(payload)
	target := before * 3 / 4
	payload["previous_thread_summary"] = threeQuarters(str(payload, "previous_thread_summary"))
	if rows, ok := payload["previous_events_in_thread"].([]M); ok {
		compact := make([]M, len(rows))
		for i, row := range rows {
			compact[i] = pick(row, "occurred_at", "author", "direction", "subject", "participants", "semantic_summary")
			compact[i]["semantic_summary"] = threeQuarters(str(row, "semantic_summary"))
		}
		payload["previous_events_in_thread"] = compact
	}
	if retryHistoryBytes(payload) > target {
		if tasks, ok := payload["active_tasks_in_thread"].([]M); ok {
			compact := make([]M, len(tasks))
			for i, task := range tasks {
				compact[i] = pick(task, "id", "title", "status", "priority", "due_at", "description", "evidence")
				compact[i]["description"] = bounded(str(task, "description"), 300)
				compact[i]["evidence"] = bounded(str(task, "evidence"), 300)
			}
			payload["active_tasks_in_thread"] = compact
		}
	}
	if retryHistoryBytes(payload) > target {
		trimRetrySummaryToBudget(payload, target)
	}
	if rows, ok := payload["previous_events_in_thread"].([]M); ok {
		for len(rows) > 1 && retryHistoryBytes(payload) > target {
			rows = rows[:len(rows)-1]
			payload["previous_events_in_thread"] = rows
		}
	}
	return before, retryHistoryBytes(payload)
}

func trimRetrySummaryToBudget(payload M, target int) {
	summary := str(payload, "previous_thread_summary")
	runes := []rune(summary)
	if len(runes) <= 80 {
		return
	}
	best := 80
	low, high := 80, len(runes)
	for low <= high {
		mid := (low + high) / 2
		payload["previous_thread_summary"] = bounded(summary, mid)
		if retryHistoryBytes(payload) <= target {
			best = mid
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	payload["previous_thread_summary"] = bounded(summary, best)
}
