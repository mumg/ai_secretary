package server

import (
	"slices"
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

// The accepted domain step outranks incidental dependencies of other skills.
func chatProgramStepTools(catalog, loaded []M, step, understanding M, query string) []M {
	phase := str(step, "title") + " " + str(step, "expected_result")
	query += " " + str(understanding, "goal") + " " + strings.Join(stringsArray(understanding["completion_criteria"]), " ") + " " + strings.Join(stringsArray(understanding["scope"]), " ")
	type scored struct {
		tool  M
		score float64
	}
	matches := []scored{}
	for _, tool := range catalog {
		if score := toolLexicalScore(phase, tool); score >= 4 {
			matches = append(matches, scored{tool, score*2 + toolLexicalScore(query, tool)})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	selected := []M{}
	for _, match := range matches {
		if len(selected) >= 6 {
			break
		}
		selected = append(selected, match.tool)
	}
	fallback := chatMergeTools(chatRelevantTools(catalog, query, 8), loaded, len(catalog))
	return chatMergeTools(selected, fallback, len(catalog))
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
	// The server itself points compacted objects and observations to
	// core.context.refresh and core.execution.result, so their contracts stay.
	for _, id := range []string{"core.tools.search", "core.chat_context.read", "core.chat_context.read_message", "core.chat_context.list_messages", "core.chat_context.save", "core.chat_context.list", "core.review", "core.skills.search", "core.skills.read", "core.skills.read_file", "core.context.refresh", "core.execution.result"} {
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
		// Never replace the primary contract for the accepted step with an
		// unrelated smaller tool just because its schema exceeds the share.
		// The request-wide token budget still checks the complete prompt.
		if used > 0 && used+size > limit {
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

// A method's entry reader must not be starved by generic lexical matches on
// the first domain step. Later steps retain their own format-specific priority.
func (q *request) chatInitialSkillReaders(agent M, catalog, files []M) []M {
	if num(obj(agent, "execution_plan"), "cursor") > 0 {
		return nil
	}
	readers := []M{}
	for _, pin := range workflowRecords(agent["skills"]) {
		rows := q.rows("SELECT digest,enabled,requirements FROM installed_skills WHERE id=$1", pin["id"])
		if len(rows) == 0 || !boolean(rows[0], "enabled") || rows[0]["digest"] != pin["digest"] {
			continue
		}
		dependencies := workflowRecords(obj(rows[0], "requirements")["tools"])
		for _, needed := range dependencies {
			if boolean(needed, "optional") {
				continue
			}
			resolved := q.skillDependencies(M{"tools": []M{needed}})
			found := false
			for _, candidate := range workflowRecords(resolved["tools"]) {
				tool := chatProgramTool(catalog, str(candidate, "id"))
				if tool == nil || boolean(tool, "side_effects") {
					continue
				}
				if len(files) == 0 && slices.Contains(stringsArray(obj(tool, "input_schema")["required"]), "file_id") {
					continue
				}
				readers = chatMergeTools(readers, []M{tool}, 3)
				found = true
			}
			if found {
				break
			}
		}
	}
	return readers
}
