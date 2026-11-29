package server

import (
	"slices"
	"sort"
	"strings"
)

const chatToolSearchID = "core.tools.search"

func chatSessionTools(catalog, observations []M, drafts ...M) []M {
	search := M{
		"id": chatToolSearchID, "name": "Найти инструменты",
		"instructions": "Ищет доступные функции по имени, ID или короткому описанию действия. Точный ID выбирает один инструмент. Найденные функции и их схемы появятся в следующем запросе к модели.",
		"input_schema": toolObject(M{"query": M{"type": "string", "minLength": 1}}, "query"),
	}
	available := []M{search}
	seen := stringSet{chatToolSearchID: true}
	add := func(id string) {
		if tool := chatCatalogTool(catalog, id); tool != nil && !seen[id] {
			available = append(available, tool)
			seen[id] = true
		}
	}
	for _, id := range []string{"core.skills.search", "core.skills.read", "core.skills.read_file"} {
		add(id)
	}
	for _, observation := range observations {
		if observation["tool_id"] == chatToolSearchID && observation["status"] == "COMPLETED" {
			for _, item := range workflowRecords(obj(observation, "result")["items"]) {
				add(str(item, "id"))
			}
		}
	}
	for _, draft := range drafts {
		add(str(draft, "inspection_tool_id"))
		if boolean(draft, "inspected") {
			add(str(draft, "preview_tool_id"))
		}
	}
	return available
}

// Planning uses short contracts and may identify tools for future results.
// Resolve discovered tools and active skill dependencies against today's catalog.
func chatPlanningTools(catalog, available, discovered, skills []M) []M {
	seen := stringSet{}
	for _, tool := range available {
		seen[str(tool, "id")] = true
	}
	add := func(id string) {
		if tool := chatCatalogTool(catalog, id); tool != nil && !seen[id] {
			available = append(available, tool)
			seen[id] = true
		}
	}
	for _, tool := range discovered {
		add(str(tool, "id"))
	}
	for _, skill := range skills {
		if skill["status"] == "active" {
			for _, id := range stringsArray(skill["tool_ids"]) {
				add(id)
			}
		}
	}
	return available
}

func chatSearchForTools(catalog []M, query string) M {
	query = strings.TrimSpace(query)
	var items []M
	for _, tool := range catalog {
		id := str(tool, "id")
		if strings.EqualFold(query, id) || strings.EqualFold(query, toolPublicID(id)) || strings.EqualFold(query, chatToolWireName(id)) {
			items = []M{tool}
			break
		}
	}
	if items == nil && len(toolWords(query)) != 0 {
		items = chatMatchingTools(catalog, query, 5, 1)
	}
	matches := toolCatalogSummary(items)
	for _, item := range matches {
		item["function_name"] = chatToolWireName(str(item, "id"))
	}
	return M{"items": matches}
}

// Local matching only selects contracts; it never executes or authorizes them.
// Keep explicit tool/package names ahead of incidental mentions in instructions.
func chatRelevantTools(catalog []M, query string, limit int) []M {
	return chatMatchingTools(catalog, query, limit, 4)
}

func chatMatchingTools(catalog []M, query string, limit int, minScore float64) []M {
	type match struct {
		tool  M
		score float64
	}
	matches := []match{}
	for _, tool := range catalog {
		if score := toolLexicalScore(query, tool); score >= minScore {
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
func chatStepTools(catalog, loaded []M, step, understanding M, query string) []M {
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
	return chatToolCompanions(catalog, chatMergeTools(selected, fallback, len(catalog)))
}

// Some tools only make sense together. Finding knowledge documents without
// the per-document research step left a summary over many documents to
// paging through search excerpts, so the research tool follows its finders.
var chatCompanionTools = map[string][]string{
	"core.knowledge.list":    {"core.knowledge.extract", "core.knowledge.objects"},
	"core.archive.search":    {"core.knowledge.extract", "core.knowledge.objects"},
	"core.knowledge.read":    {"core.knowledge.extract"},
	"core.memory.search":     {"core.knowledge.objects"},
	"core.knowledge.objects": {"core.knowledge.extract", "core.memory.read"},
}

func chatToolCompanions(catalog, tools []M) []M {
	out := tools
	for _, tool := range tools {
		for _, id := range chatCompanionTools[str(tool, "id")] {
			if chatCatalogTool(out, id) == nil {
				if companion := chatCatalogTool(catalog, id); companion != nil {
					out = append(out, companion)
				}
			}
		}
	}
	return out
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
	for _, id := range []string{"core.tools.search", "core.review", "core.skills.search", "core.skills.read", "core.skills.read_file", "core.context.refresh", "core.execution.result"} {
		if tool := chatCatalogTool(catalog, id); tool != nil {
			items = append(items, tool)
			seen[id] = true
		}
	}
	// Core preparation readers are known without discovery, including memory
	// and source readers that were not in the small execution kernel above.
	for _, tool := range catalog {
		id := str(tool, "id")
		if chatPlannerContextRead(id) && !seen[id] {
			items = append(items, tool)
			seen[id] = true
		}
	}
	// Discovery gets its own allowance; the kernel cannot starve it.
	used := 0
	referenceOwner := ""
	for _, old := range loaded {
		id := str(old, "id")
		tool := chatCatalogTool(catalog, id)
		if tool == nil || seen[id] {
			continue
		}
		if used == 0 && boolean(tool, "supports_context_reference") {
			referenceOwner, _, _ = strings.Cut(id, ":")
		}
		size := llmTokenSize(tool)
		// Never replace the primary contract for the accepted step with an
		// unrelated smaller tool just because its schema exceeds the share.
		// The request-wide token budget still checks the complete prompt.
		if used > 0 && used+size > limit {
			owner, _, _ := strings.Cut(id, ":")
			compact := M(nil)
			if referenceOwner != "" && owner == referenceOwner {
				compact = chatReferenceOnlyContract(tool)
			}
			if compact != nil {
				tool, size = compact, llmTokenSize(compact)
			} else if size > 1500 {
				continue
			}
		}
		items, used = append(items, tool), used+size
		seen[id] = true
	}
	return items
}

// A known sibling remains callable through the host's existing context
// transport without repeating the whole inline document schema. This is a
// strict subset of the published contract; dispatch still validates it fully.
func chatReferenceOnlyContract(tool M) M {
	if !boolean(tool, "supports_context_reference") {
		return nil
	}
	schema := workflowClone(obj(tool, "input_schema"))
	properties := obj(schema, "properties")
	for _, keyword := range []string{"$ref", "oneOf", "allOf", "not", "if", "then", "else", "dependentSchemas"} {
		if schema[keyword] != nil {
			return nil
		}
	}
	if properties["context_id"] == nil || properties["context_revision"] == nil {
		return nil
	}
	kept := M{}
	for name, value := range properties {
		typeName := str(obj(M{"schema": value}, "schema"), "type")
		if name == "context_patch" || name == "context_id" || name == "context_revision" || typeName == "string" || typeName == "integer" || typeName == "number" || typeName == "boolean" {
			kept[name] = value
		}
	}
	for _, name := range stringsArray(schema["required"]) {
		if kept[name] == nil {
			return nil
		}
	}
	if branches := workflowRecords(schema["anyOf"]); len(branches) > 0 {
		found := false
		for _, branch := range branches {
			required := stringsArray(branch["required"])
			if !slices.Contains(required, "context_id") || !slices.Contains(required, "context_revision") {
				continue
			}
			valid := true
			for _, name := range required {
				valid = valid && kept[name] != nil
			}
			if valid {
				schema["anyOf"] = []M{branch}
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	schema["properties"], schema["additionalProperties"] = kept, false
	required := stringsArray(schema["required"])
	for _, name := range []string{"context_id", "context_revision"} {
		if !slices.Contains(required, name) {
			required = append(required, name)
		}
	}
	schema["required"] = required
	result := workflowClone(tool)
	result["input_schema"], result["context_reference_only"] = schema, true
	result["instructions"] = "Сокращённый контракт: вызывай по context_id/context_revision сохранённого макета. Полная схема данных доступна в результате core.tools.search; для inline-вызова перечитай полный контракт. " + str(tool, "instructions")
	return result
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

// chatPlanningCatalog is what planning and assessment are offered. The whole
// catalog is offered while it takes a small share of the window: with
// descriptions when they fit, otherwise by identifier and name, which still
// tell the planner what every instrument does. Measured with six plugins and
// an unknown window: descriptions took 12 500 tokens against a limit of 6 000,
// names 5 000. A larger catalog keeps the execution selection and adds what
// matches the request, one match being enough.
func chatPlanningCatalog(catalog, selected []M, query string, window int) []M {
	limit := max(6000, window/8)
	if llmTokenSize(chatDecisionTools(catalog, "planning", M{}, M{})) <= limit {
		return catalog
	}
	brief := make([]M, 0, len(catalog))
	for _, tool := range catalog {
		tool = copyMap(tool)
		tool["brief"] = true
		brief = append(brief, tool)
	}
	if llmTokenSize(chatDecisionTools(brief, "planning", M{}, M{})) <= limit {
		return brief
	}
	return chatMergeTools(selected, chatMatchingTools(catalog, query, toolSearchMaxLimit, 1), len(catalog))
}

func chatDiscoveredToolsFirst(catalog, ranked, discovered []M) []M {
	// The last explicit search is more specific than lexical guesses for an
	// earlier plan step. Keep its first current contract callable even when
	// a larger creator/inspector would otherwise consume the whole allowance.
	// Resolve against today's catalog, never a persisted schema snapshot.
	for _, candidate := range discovered {
		if current := chatCatalogTool(catalog, str(candidate, "id")); current != nil {
			return chatMergeTools([]M{current}, ranked, len(catalog))
		}
	}
	return ranked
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
				tool := chatCatalogTool(catalog, str(candidate, "id"))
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
