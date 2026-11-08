package server

import (
	"sort"
	"strings"
)

// Local matching only selects contracts; it never executes or authorizes them.
// Keep explicit tool/package names ahead of incidental mentions in instructions.
func chatRelevantTools(catalog []M, query string, limit int) []M {
	type match struct {
		tool  M
		score float64
	}
	matches := []match{}
	for _, tool := range catalog {
		if score := toolLexicalScore(query, tool); score >= 4 {
			matches = append(matches, match{tool, score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	items := []M{}
	for _, m := range matches {
		if len(items) >= limit {
			break
		}
		items = append(items, m.tool)
	}
	return items
}

// Match only plugin-owned URL rules and executable read-only contracts. This
// selects capabilities, not an action or permission from the linked content.
func (q *request) chatLinkedResourceTools(query string, catalog []M) []M {
	owners := map[string]bool{}
	for _, ref := range extractResourceReferences(query, q.activeResourceRules()) {
		owners[ref.Rule.PluginID] = true
	}
	items := []M{}
	for _, tool := range catalog {
		owner, _, ok := strings.Cut(str(tool, "id"), ":")
		if ok && owners[owner] && !boolean(tool, "side_effects") {
			items = append(items, tool)
		}
	}
	return items
}

// The whole catalog is offered while it takes a small share of the model
// window; larger catalogs keep reader tools plus searched contracts.
func chatAvailableTools(catalog, loaded []M, window ...int) []M {
	limit := 6000
	if len(window) > 0 {
		limit = max(limit, window[0]/8)
	}
	if llmTokenSize(catalog) <= limit {
		return catalog
	}
	// Keep a small execution/memory kernel. The old 32 essential tools
	// consumed the entire budget before any discovered plugin contracts.
	items, seen := []M{}, stringSet{}
	for _, id := range []string{"core.tools.search", "core.chat_context.read", "core.chat_context.save", "core.chat_context.list", "core.review", "core.skills.search", "core.skills.read", "core.skills.read_file"} {
		if tool := chatProgramTool(catalog, id); tool != nil {
			items = append(items, tool)
			seen[id] = true
		}
	}
	// Discovery gets its own allowance; the kernel cannot starve it.
	used := 0
	for _, old := range loaded {
		id := str(old, "id")
		tool := chatProgramTool(catalog, id)
		if tool == nil || seen[id] {
			continue
		}
		size := llmTokenSize(tool)
		if used+size > limit {
			continue // tools.search remains available inside the script.
		}
		items, used = append(items, tool), used+size
		seen[id] = true
	}
	return items
}

func chatMergeTools(first, second []M, limit int) []M {
	items, seen := []M{}, map[string]bool{}
	for _, list := range [][]M{first, second} {
		for _, item := range list {
			id := str(item, "id")
			if !seen[id] && len(items) < limit {
				items = append(items, item)
				seen[id] = true
			}
		}
	}
	return items
}

func chatUserMessages(history any) []M {
	messages := []M{}
	for _, message := range workflowRecords(fitChatHistory(history)) {
		if message["role"] == "user" {
			messages = append(messages, pick(message, "role", "content"))
		}
	}
	return messages
}
