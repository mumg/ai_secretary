package server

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
		case "core.chat_context.list_messages", "core.chat_context.read_message", "core.chat_context.save", "core.chat_context.read", "core.chat_context.list", "core.memory.save", "core.memory.search", "core.memory.read", "core.memory.forget", "core.skills.search", "core.skills.read", "core.skills.read_file", "core.tools.search", "core.review", "core.execution.result", "core.context.refresh", "core.archive.search":
			essential = append(essential, tool)
		}
	}
	return chatMergeTools(essential, loaded, 27)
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
