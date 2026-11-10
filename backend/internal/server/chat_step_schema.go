package server

import (
	"encoding/json"
	"slices"
	"strings"
)

// Preparation uses built-in contracts even when the selectable catalog is
// empty. Each function ID stays paired with its own exact argument schema.
func chatPreparationCallSchema(components []M, allowed func(string) bool) M {
	variants := []M{}
	for _, tool := range components {
		id := str(tool, "id")
		if allowed(id) {
			variants = append(variants, toolObject(M{"tool_id": M{"type": "string", "const": id}, "arguments": tool["parameters_schema"]}, "tool_id", "arguments"))
		}
	}
	return M{"anyOf": variants}
}

// Keep the argument boundary beside its tool ID in the generation grammar.
// Nested document bodies remain in the full catalog contract and are checked
// exactly at dispatch; duplicating them here can exhaust the model window.
func chatToolArgumentBoundary(schema M) M {
	if len(schema) == 0 || schema["$ref"] != nil {
		return M{"type": "object"}
	}
	out := M{}
	for _, key := range []string{"type", "required", "additionalProperties", "minProperties", "maxProperties"} {
		if value, exists := schema[key]; exists {
			if key == "additionalProperties" {
				if _, scalar := value.(bool); !scalar {
					value = true
				}
			}
			out[key] = value
		}
	}
	if properties, exists := schema["properties"]; exists {
		fields := M{}
		for key, value := range obj(M{"properties": properties}, "properties") {
			field := obj(M{"field": value}, "field")
			shallow := M{}
			for _, constraint := range []string{"type", "enum", "const", "format", "pattern", "minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems"} {
				if value, exists := field[constraint]; exists {
					shallow[constraint] = value
				}
			}
			if shallow["type"] == "array" {
				// Explicit generic items keep the array shape without
				// duplicating the complete document body in this grammar.
				shallow["items"] = M{}
			}
			if shallow["pattern"] != nil {
				// JSON Schema pattern searches within the string. Hosted
				// grammars often require a full match; preserve search semantics
				// explicitly so a suffix does not force a bare file extension.
				if pattern, ok := shallow["pattern"].(string); ok {
					shallow["pattern"] = chatSearchPattern(pattern)
				}
				// Some hosted grammar compilers silently return no choices
				// when a pattern and length bounds share a string schema.
				// Exact length limits remain checked before tool dispatch.
				delete(shallow, "minLength")
				delete(shallow, "maxLength")
			}
			fields[key] = shallow
		}
		out["properties"] = fields
	}
	for _, key := range []string{"anyOf", "allOf", "oneOf"} {
		if branches, exists := schema[key]; exists {
			variants := []M{}
			for _, branch := range workflowRecords(branches) {
				variants = append(variants, chatToolArgumentBoundary(branch))
			}
			// Relaxing nested branches can make oneOf overlap. anyOf keeps
			// this boundary a superset of the exact runtime contract.
			if key == "oneOf" {
				out["allOf"] = append(workflowRecords(out["allOf"]), M{"anyOf": variants})
			} else {
				out[key] = variants
			}
		}
	}
	return chatGrammarObjectVariants(out)
}

// chatGrammarFragment reports a composition branch that only adds object
// keywords, such as {"required":["context_id","context_revision"]}.
func chatGrammarFragment(branch M) bool {
	if kind, typed := branch["type"]; typed && kind != "object" {
		return false
	}
	for key := range branch {
		if key != "type" && key != "required" && key != "properties" {
			return false
		}
	}
	return true
}

// chatGrammarMerge adds a fragment's required names and new fields to a
// copy of base. A field already defined by base keeps the base constraint,
// so the merged object never rejects a value accepted at dispatch.
func chatGrammarMerge(base, fragment M) M {
	merged := workflowClone(base)
	required := stringsArray(merged["required"])
	for _, name := range stringsArray(fragment["required"]) {
		if !slices.Contains(required, name) {
			required = append(required, name)
		}
	}
	if len(required) > 0 || merged["required"] != nil {
		merged["required"] = required
	}
	if extra := obj(fragment, "properties"); len(extra) > 0 {
		fields := obj(merged, "properties")
		for name, field := range extra {
			if _, exists := fields[name]; !exists {
				fields[name] = field
			}
		}
		merged["properties"] = fields
	}
	return merged
}

// Hosted grammar compilers (MWS, llama.cpp-based servers) silently stop
// constraining an object whose anyOf branches carry only "required": the
// model may then put another tool's arguments under this tool_id. Expand
// such alternatives into complete object variants the compilers enforce.
// Branches with their own types or nested compositions are left unchanged.
func chatGrammarObjectVariants(out M) M {
	if len(obj(out, "properties")) == 0 {
		return out
	}
	base := workflowClone(out)
	delete(base, "anyOf")
	delete(base, "allOf")
	conjunction := []M{}
	for _, branch := range workflowRecords(out["allOf"]) {
		if chatGrammarFragment(branch) {
			base = chatGrammarMerge(base, branch)
		} else {
			conjunction = append(conjunction, branch)
		}
	}
	// A wrapped oneOf arrives as allOf:[{anyOf:[...]}]; expand only when it
	// is the sole remaining condition.
	alternatives := workflowRecords(out["anyOf"])
	if len(alternatives) == 0 && len(conjunction) == 1 && len(conjunction[0]) == 1 && conjunction[0]["anyOf"] != nil {
		alternatives, conjunction = workflowRecords(conjunction[0]["anyOf"]), nil
	} else if len(alternatives) > 0 && len(conjunction) > 0 {
		return out
	}
	if len(conjunction) > 0 {
		base["allOf"] = conjunction
		return base
	}
	if len(alternatives) == 0 {
		return base
	}
	variants := []M{}
	for _, branch := range alternatives {
		if !chatGrammarFragment(branch) {
			base["anyOf"] = alternatives
			return base
		}
		variants = append(variants, chatGrammarMerge(base, branch))
	}
	if len(variants) == 1 {
		return variants[0]
	}
	return M{"anyOf": variants}
}

func chatBatchCallSchema(tools []M) M {
	variants := []M{}
	for _, tool := range tools {
		id := str(tool, "id")
		if id == "" || chatSkillPreparationTool(id) {
			continue
		}
		variants = append(variants, toolObject(M{
			"tool_id":        M{"type": "string", "const": id},
			"arguments":      chatToolArgumentBoundary(obj(tool, "input_schema")),
			"require_review": M{"type": "boolean"},
		}, "tool_id", "arguments"))
	}
	return M{"anyOf": variants}
}

func chatBatchFinishSchema() M {
	return M{"anyOf": []M{
		toolObject(M{"action": M{"type": "string", "const": "verify"}, "achievements": M{"type": "array", "minItems": 1, "maxItems": 20, "items": M{"type": "string", "minLength": 1, "maxLength": 2000}}}, "action", "achievements"),
		toolObject(M{"action": M{"type": "string", "const": "plan_next_batch"}, "instruction": M{"type": "string", "minLength": 1, "maxLength": 2000}}, "action", "instruction"),
	}}
}

func chatBatchBlockerKnown(input M) bool {
	if review := obj(input, "batch_verification"); len(review) > 0 && review["verified"] == false {
		return true
	}
	for _, observation := range workflowRecords(input["observations"]) {
		switch str(observation, "status") {
		case "invalid_call", "FAILED", "UNKNOWN", "REJECTED", "CANCELLED":
			return true
		}
	}
	for _, key := range []string{"skill_preparation", "context_preparation"} {
		for _, result := range workflowRecords(input[key]) {
			if str(result, "error") != "" {
				return true
			}
		}
	}
	return false
}

// chatStepGenerationSchema narrows the decision schema to the pipeline phase:
// planning cannot call tools, execution runs batches of the current step and
// may stop only with a confirmed obstacle, assessment answers or replans.
// The initial assessment answers only an achieved goal; replanning after new
// chat input or a rejected interpretation may also report a blocker.
func chatStepGenerationSchema(base json.RawMessage, ids []string, input M, name string) json.RawMessage {
	phase := chatPipelineSchemaPhase(name, input)
	hasPlan, replanning := len(obj(input, "execution_plan")) > 0, len(obj(input, "replan_request")) > 0
	currentStepID := str(obj(input, "execution_step"), "id")
	var schema M
	check(json.Unmarshal(base, &schema))
	branches := []M{}
	for _, branch := range workflowRecords(schema["anyOf"]) {
		properties := obj(branch, "properties")
		action := str(obj(properties, "action"), "const")
		switch action {
		case "batch":
			if phase != "execution" {
				continue
			}
			if currentStepID != "" {
				properties["execution_step_id"] = M{"type": "string", "const": currentStepID}
			}
			// New batches always plan their terminal model request before tools
			// run. Legacy completion flags remain readable for in-flight tasks.
			properties["finish"] = chatBatchFinishSchema()
			if boolean(input, "batch_verification_due") {
				properties["finish"] = workflowRecords(chatBatchFinishSchema()["anyOf"])[0]
			}
			delete(properties, "step_complete")
			branch["required"] = []string{"action", "execution_step_id", "calls", "finish"}
			delete(branch, "anyOf")
			batchIDs := []string{}
			for _, id := range ids {
				if !chatSkillPreparationTool(id) {
					batchIDs = append(batchIDs, id)
				}
			}
			if len(batchIDs) > 0 {
				obj(obj(obj(properties, "calls"), "items"), "properties")["tool_id"] = M{"type": "string", "enum": batchIDs}
			}
			if callable := chatCallableTools(workflowRecords(input["tools"])); len(callable) > 0 {
				obj(properties, "calls")["items"] = chatBatchCallSchema(callable)
			}
			if !chatBatchEmptyHandoffAllowed(obj(input, "batch_continuation")) {
				if boolean(input, "batch_verification_due") {
					branches = append(branches, branch)
					continue
				}
				// Match the executor: no initial empty planning request, no
				// handoff after only rejected calls, and no second empty handoff.
				withCalls := workflowClone(branch)
				obj(obj(withCalls, "properties"), "calls")["minItems"] = 1
				verification := workflowClone(branch)
				obj(verification, "properties")["finish"] = workflowRecords(chatBatchFinishSchema()["anyOf"])[0]
				branches = append(branches, withCalls, verification)
				continue
			}
		case "answer":
			if phase == "execution" && (boolean(input, "batch_verification_due") || !chatBatchBlockerKnown(input)) {
				continue
			}
			status := obj(obj(obj(properties, "completion"), "properties"), "status")
			switch phase {
			case "planning":
				// The initial assessment states the understood goal and plan.
				// Replanning after new chat input may also stop honestly.
				status["enum"] = []string{"achieved"}
				if replanning {
					status["enum"] = []string{"achieved", "blocked"}
				}
				required := stringsArray(branch["required"])
				for _, field := range []string{"understanding", "plan"} {
					if !slices.Contains(required, field) {
						required = append(required, field)
					}
				}
				branch["required"] = required
			case "execution":
				status["enum"] = []string{"blocked"}
			}
		case "plan":
			if hasPlan {
				required := stringsArray(branch["required"])
				if !slices.Contains(required, "replan_reason") {
					branch["required"] = append(required, "replan_reason")
				}
			}
		case "prepare_skills":
			obj(properties, "calls")["items"] = chatSkillPreparationCallSchema()
		case "prepare_context":
			obj(properties, "calls")["items"] = chatContextPreparationCallSchema()
		default:
			continue
		}
		branches = append(branches, branch)
	}
	schema["anyOf"] = branches
	return workflowJSON(schema)
}

// chatSearchPattern rewrites a JSON Schema pattern (search semantics) as an
// equivalent full-match expression. Anchors stay outside the group: OpenAI
// strict decoding returns an empty answer for "(?:\\.pptx$)[\\s\\S]*$".
func chatSearchPattern(pattern string) string {
	escaped := func(index int) bool {
		count := 0
		for i := index - 1; i >= 0 && pattern[i] == '\\'; i-- {
			count++
		}
		return count%2 == 1
	}
	depth, class, alternation := 0, false, false
	for i := 0; i < len(pattern); i++ {
		if escaped(i) {
			continue
		}
		switch c := pattern[i]; {
		case class:
			class = c != ']'
		case c == '[':
			class = true
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '|' && depth == 0:
			alternation = true
		}
	}
	start := strings.HasPrefix(pattern, "^")
	end := strings.HasSuffix(pattern, "$") && !escaped(len(pattern)-1)
	if alternation || pattern == "" {
		return `^[\s\S]*(?:` + pattern + `)[\s\S]*$`
	}
	core := pattern
	if start {
		core = core[1:]
	}
	if end && len(core) > 0 {
		core = core[:len(core)-1]
	}
	prefix, suffix := `^[\s\S]*`, `[\s\S]*$`
	if start {
		prefix = "^"
	}
	if end {
		suffix = "$"
	}
	return prefix + "(?:" + core + ")" + suffix
}
