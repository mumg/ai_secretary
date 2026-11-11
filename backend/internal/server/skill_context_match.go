package server

import (
	"regexp"
	"strings"
)

// Context matching selects a method, never authorizes an external action.
// All configured conditions must hold on the server-loaded object.
func skillMatchesObject(skill, object M) bool {
	rule := obj(obj(obj(obj(skill, "metadata"), "metadata"), "secretary"), "context_match")
	if len(rule) == 0 || str(rule, "object_type") == "" || str(rule, "object_type") != str(object, "type") {
		return false
	}
	data := obj(object, "data")
	pattern := str(rule, "source_url_regex")
	lines := stringsArray(rule["text_lines"])
	if pattern == "" || len(pattern) > 512 || len(lines) == 0 || len(lines) > 16 {
		return false
	}
	re, err := regexp.Compile(pattern)
	if err != nil || !re.MatchString(str(obj(data, "source"), "source_url")) {
		return false
	}
	actual := map[string]bool{}
	for _, line := range strings.Split(str(data, "description"), "\n") {
		actual[strings.TrimSpace(line)] = true
	}
	for _, line := range lines {
		if len(line) == 0 || len(line) > 1000 || !actual[strings.TrimSpace(line)] {
			return false
		}
	}
	return true
}

func (q *request) chatSkillCandidates(original M, query string, limit int) []M {
	if limit < 1 || limit > 20 {
		limit = 8
	}
	object := obj(original, "object_context")
	preferences := q.chatSkillPreferences(original)
	result, seen := []M{}, map[string]bool{}
	for _, skill := range q.rows("SELECT id,description,digest,metadata FROM installed_skills WHERE enabled ORDER BY id") {
		if active, chosen := preferences[str(skill, "id")]; chosen && !active {
			continue
		}
		if !skillMatchesObject(skill, object) || len(result) >= limit {
			continue
		}
		item := pick(skill, "id", "description", "digest")
		item["context_matched"] = true
		result = append(result, item)
		seen[str(skill, "id")] = true
	}
	// Short follow-ups such as “change the layout” still inherit the object's
	// topic without searching or exposing unrelated conversations.
	data := obj(object, "data")
	query += " " + str(data, "title") + " " + bounded(str(data, "description"), 2000)
	for _, item := range q.skillSearch(query, 20) {
		if active, chosen := preferences[str(item, "id")]; chosen && !active {
			continue
		}
		if len(result) >= limit {
			break
		}
		if !seen[str(item, "id")] {
			result = append(result, item)
			seen[str(item, "id")] = true
		}
	}
	return result
}

func (q *request) chatActivateContextSkills(original, agent M) {
	matched := map[string]bool{}
	methods := []M{}
	for _, candidate := range q.chatSkillCandidates(original, str(original, "query"), 8) {
		if !boolean(candidate, "context_matched") || len(methods) >= 3 {
			continue
		}
		skill := q.skillRead(str(candidate, "id"))
		if boolean(obj(skill, "dependencies"), "available") {
			matched[str(skill, "id")] = true
			methods = append(methods, skill)
		}
	}
	previous := map[string]bool{}
	for _, id := range stringsArray(agent["context_skill_ids"]) {
		previous[id] = true
	}
	kept := []M{}
	for _, pin := range workflowRecords(agent["skills"]) {
		if !previous[str(pin, "id")] || matched[str(pin, "id")] {
			kept = append(kept, pin)
		}
	}
	agent["skills"] = kept
	// Automatic reactivation must not move dependencies ahead of contracts
	// explicitly discovered by the latest decision. Explicit skill reads still
	// prioritize their dependencies through chatRememberSkill.
	loaded := workflowRecords(agent["loaded"])
	ids := []string{}
	for i := len(methods) - 1; i >= 0; i-- {
		chatRememberSkill(agent, methods[i])
		ids = append(ids, str(methods[i], "id"))
	}
	agent["loaded"] = chatMergeTools(loaded, workflowRecords(agent["loaded"]), 24)
	agent["context_skill_ids"] = ids
	q.chatApplySkillPreferences(original, agent)
}
