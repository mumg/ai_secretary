package server

import "strings"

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
	essential := []M{}
	for _, tool := range catalog {
		switch tool["id"] {
		case "core.application.capabilities", "core.chat_context.list_messages", "core.chat_context.read_message", "core.chat_context.save", "core.chat_context.patch", "core.chat_context.read", "core.chat_context.list", "core.chat_context.remember", "core.chat_context.search", "core.chat_context.read_preview", "core.chat_context.read_source", "core.memory.save", "core.memory.search", "core.memory.read", "core.memory.forget", "core.memory.clear", "core.skills.search", "core.skills.read", "core.skills.read_file", "core.skills.preview", "core.skills.save", "core.tools.search", "core.review", "core.execution.result", "core.context.refresh", "core.archive.search", "core.links.search", "core.links.list", "core.knowledge.list", "core.knowledge.read":
			essential = append(essential, tool)
		}
	}
	return chatMergeTools(essential, loaded, len(essential)+8)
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
