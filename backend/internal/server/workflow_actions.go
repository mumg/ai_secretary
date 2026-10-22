package server

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var workflowActionOperators = []string{"equals", "not_equals", "contains", "not_contains", "starts_with", "ends_with", "matches", "exists", "not_exists", "greater", "greater_or_equal", "less", "less_or_equal", "in", "not_in", "is_me"}

func workflowActionSchema() M {
	return M{"type": "object", "required": []string{"id", "label"}, "additionalProperties": false, "properties": M{
		"id": M{"type": "string", "minLength": 1, "maxLength": 100}, "label": M{"type": "string", "minLength": 1, "maxLength": 200},
		"primary":          M{"type": "boolean", "title": "Выделить кнопку красным"},
		"on_check_failure": M{"type": "string", "enum": []string{"hide", "disable"}, "title": "Если проверки не пройдены"},
		"checks":           M{"type": "array", "maxItems": 256, "items": M{"type": "object", "additionalProperties": false, "required": []string{"path", "operator"}, "properties": M{"path": M{"type": "string", "minLength": 1, "maxLength": 500}, "operator": M{"type": "string", "enum": workflowActionOperators}, "value": M{}, "ignore_case": M{"type": "boolean"}}}},
	}}
}

// Old graph-level declarations remain readable. New declarations belong to a
// trigger; object types and source restrictions are inherited from that trigger.
func workflowGraphActions(g workflowGraph) []M {
	actions := append([]M{}, g.Actions...)
	for _, n := range g.Nodes {
		if n.Type != "core.trigger" || len(obj(n.Parameters, "action")) == 0 {
			continue
		}
		a := workflowClone(obj(n.Parameters, "action"))
		a["node"] = n.ID
		a["object_types"] = workflowTriggerTypes(n)
		a["source_ids"] = n.Parameters["source_ids"]
		actions = append(actions, a)
	}
	return actions
}
func workflowActionSupports(a M, kind string, input M) bool {
	actual := workflowObjectType(kind)
	if kind == "event" || kind == "email" || kind == "message" {
		actual = workflowObjectType(str(obj(input, "original"), "event_type"))
		if obj(obj(obj(input, "original"), "raw_headers"), "External-Task")["object_type"] == "merge_request" {
			actual = "merge_request"
		}
	}
	communication := kind == "event" || kind == "email" || kind == "message" || kind == "merge_request"
	if communication && kind != "event" && workflowObjectType(kind) != actual {
		return false
	}
	match := false
	for _, t := range stringsArray(a["object_types"]) {
		match = match || t == "any" || workflowObjectType(t) == actual || (communication && t == "event")
	}

	if !match {
		return false
	}
	sources := stringsArray(a["source_ids"])
	if len(sources) == 0 {
		return true
	}
	for _, source := range sources {
		if source == str(obj(input, "source"), "id") {
			return true
		}
	}
	return false
}
func workflowActionCreator(input M) M {
	original := obj(input, "original")
	for _, key := range []string{"creator", "created_by"} {
		if person := obj(original, key); len(person) > 0 {
			return person
		}
		if value := str(original, key); value != "" {
			people := authorPeople(value)
			if len(people) > 0 {
				return people[0]
			}
		}
	}
	if boolean(original, "manually_created") {
		return M{"id": "owner", "kind": "application_user"}
	}
	if sender := obj(input, "sender"); len(sender) > 0 {
		return sender
	}
	if person := obj(original, "author"); len(person) > 0 {
		return person
	}
	if author := str(original, "author"); author != "" {
		people := authorPeople(author)
		if len(people) > 0 {
			return people[0]
		}
	}
	if organizer := obj(original, "organizer"); len(organizer) > 0 {
		return organizer
	}
	return M{}
}
func (q *request) workflowActionContext(input M) M {
	env := workflowClone(input)
	names, addresses := q.identity()
	env["creator"] = workflowActionCreator(input)
	env["actor"] = M{"id": "owner", "kind": "application_user", "names": names, "addresses": addresses}
	return env
}
func workflowActionCheck(rule M, env M) bool {
	value := workflowPath(env, str(rule, "path"))
	op := str(rule, "operator")
	expected := rule["value"]
	if op == "exists" {
		return value != nil
	}
	if op == "not_exists" {
		return value == nil
	}
	if value == nil {
		return false
	}
	if op == "is_me" {
		person := obj(M{"person": value}, "person")
		if len(person) == 0 {
			people := authorPeople(fmt.Sprint(value))
			if len(people) == 0 {
				return false
			}
			person = people[0]
		}
		if person["id"] == "owner" && person["kind"] == "application_user" {
			return true
		}
		actor := obj(env, "actor")
		return personIsUser(person, stringsArray(actor["names"]), setOf(stringsArray(actor["addresses"])))
	}
	left, lok := value.(string)
	right, rok := expected.(string)
	if boolean(rule, "ignore_case") && lok && rok {
		left = strings.ToLower(left)
		right = strings.ToLower(right)
	}
	equal := string(workflowJSON(value)) == string(workflowJSON(expected))
	if lok && rok {
		equal = left == right
	}
	switch op {
	case "equals":
		return equal
	case "not_equals":
		return !equal
	case "contains":
		return lok && rok && strings.Contains(left, right)
	case "not_contains":
		return lok && rok && !strings.Contains(left, right)
	case "starts_with":
		return lok && rok && strings.HasPrefix(left, right)
	case "ends_with":
		return lok && rok && strings.HasSuffix(left, right)
	case "matches":
		if !lok || !rok {
			return false
		}
		pattern := fmt.Sprint(expected)
		if boolean(rule, "ignore_case") {
			pattern = "(?i)" + pattern
		}
		re, err := regexp.Compile(pattern)
		return err == nil && re.MatchString(fmt.Sprint(value))
	case "greater", "greater_or_equal", "less", "less_or_equal":
		l, le := strconv.ParseFloat(fmt.Sprint(value), 64)
		r, re := strconv.ParseFloat(fmt.Sprint(expected), 64)
		if le != nil || re != nil {
			return false
		}
		switch op {
		case "greater":
			return l > r
		case "greater_or_equal":
			return l >= r
		case "less":
			return l < r
		default:
			return l <= r
		}
	case "in", "not_in":
		values, ok := workflowJSONValue(expected).([]any)
		if !ok {
			return false
		}
		found := false
		for _, candidate := range values {
			copy := workflowClone(rule)
			copy["operator"] = "equals"
			copy["value"] = candidate
			found = found || workflowActionCheck(copy, env)
		}
		if op == "not_in" {
			return !found
		}
		return found
	}
	return false
}
func workflowActionApplicable(a, env M) bool {
	for _, rule := range workflowRecords(a["checks"]) {
		if !workflowActionCheck(rule, env) {
			return false
		}
	}
	return true
}
func workflowValidateAction(a M) {
	if checks, exists := a["checks"]; exists && !workflowValidateSchema(M{"type": "object", "properties": M{"checks": obj(obj(workflowActionSchema(), "properties"), "checks")}}, M{"checks": checks}) {
		fail(422, "Некорректные условия действия")
	}

	checks := workflowRecords(a["checks"])
	for _, rule := range checks {
		op := str(rule, "operator")
		if op != "exists" && op != "not_exists" && op != "is_me" {
			if _, ok := rule["value"]; !ok {
				fail(422, "Укажите значение условия действия")
			}
		}
		switch op {
		case "contains", "not_contains", "starts_with", "ends_with", "matches":
			if _, ok := rule["value"].(string); !ok {
				fail(422, "Укажите текстовое значение условия")
			}
		}
		if op == "matches" {
			if _, err := regexp.Compile(str(rule, "value")); err != nil {
				fail(422, "Некорректное регулярное выражение условия действия")
			}
		}
		if op == "in" || op == "not_in" {
			if _, ok := workflowJSONValue(rule["value"]).([]any); !ok {
				fail(422, "Для условия в списке требуется JSON-массив")
			}
		}
	}
}

// Convert editable legacy declarations without changing published run snapshots.
// Keep the old automatic trigger and add a separate manual entry for each action.
func workflowActionEditorGraph(g workflowGraph) workflowGraph {
	if len(g.Actions) == 0 {
		return g
	}
	g = workflowDecode(workflowMap(g))
	for _, a := range g.Actions {
		n, ok := g.node(str(a, "node"))
		if !ok {
			continue
		}
		n.ID = "action-" + hash([]any{n.ID, a["id"]})[:24]
		if _, exists := g.node(n.ID); exists {
			continue
		}
		n.Name = str(a, "label")
		n.Position = []float64{n.Position[0], n.Position[1] + 160*float64(len(g.Nodes))}
		n.Parameters = workflowClone(n.Parameters)
		n.Component = nil
		types := []string{}
		for _, kind := range stringsArray(a["object_types"]) {
			types = append(types, workflowObjectType(kind))
		}
		if len(types) == 0 {
			continue
		}
		n.Parameters["object_type"] = types[0]
		if len(types) > 1 {
			n.Parameters["object_types"] = types
		} else {
			delete(n.Parameters, "object_types")
		}
		n.Parameters["action"] = pick(a, "id", "label", "checks", "primary", "on_check_failure")
		g.Nodes = append(g.Nodes, n)
		if g.Connections == nil {
			g.Connections = map[string]map[string][][]workflowConnection{}
		}
		g.Connections[n.ID] = g.Connections[str(a, "node")]
	}
	g.Actions = []M{}
	return g
}
