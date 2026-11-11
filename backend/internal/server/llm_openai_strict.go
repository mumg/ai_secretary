package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
)

// The hosted OpenAI API constrains generation by a response schema only in
// strict mode. Strict mode accepts a subset of JSON Schema: every object is
// closed and lists all its properties as required, optional fields are
// nullable, and free-form JSON is not expressible. openAIStrictSchema
// rewrites a wire schema into that subset; openAIStrictDecoder maps the
// constrained answer back so the original contract validates it unchanged.

const openAIStrictJSONHint = "JSON-значение, закодированное строкой"

var openAIStrictFormats = map[string]bool{"date-time": true, "time": true, "date": true, "duration": true, "email": true, "hostname": true, "ipv4": true, "ipv6": true, "uuid": true}

// Schemas the provider refused in strict mode fall back to the ordinary
// response format for the rest of the process lifetime.
var openAIStrictRejected sync.Map

func openAIStrictHost(cfg M) bool {
	if str(cfg, "provider") != "openai" {
		return false
	}
	parsed, err := url.Parse(str(cfg, "base_url"))
	return err == nil && strings.EqualFold(parsed.Hostname(), "api.openai.com")
}

type openAIStrictBuilder struct {
	root M
}

// resolve follows a local JSON pointer such as #/$defs/Item or
// #/properties/response/$defs/Item.
func (b openAIStrictBuilder) resolve(ref string) (M, error) {
	if ref == "#" {
		return b.root, nil
	}
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("unsupported reference %s", ref)
	}
	var node any = openAIStrictClone(b.root)
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		object, ok := node.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unresolved reference %s", ref)
		}
		node = object[part]
	}
	if object, ok := node.(map[string]any); ok {
		return M(object), nil
	}
	return nil, fmt.Errorf("unresolved reference %s", ref)
}

func openAIStrictTypes(node M) []string {
	switch value := node["type"].(type) {
	case string:
		return []string{value}
	case []any:
		types := []string{}
		for _, item := range value {
			if text, ok := item.(string); ok {
				types = append(types, text)
			}
		}
		return types
	case []string:
		return value
	}
	return nil
}

// mergeObject combines object constraints that must all hold. A property
// defined on both sides takes the overlay's (more specific) definition.
func openAIStrictMergeObject(base, overlay M) M {
	merged := workflowClone(base)
	for key, value := range overlay {
		switch key {
		case "properties":
			fields := obj(merged, "properties")
			for name, field := range obj(overlay, "properties") {
				fields[name] = field
			}
			merged["properties"] = fields
		case "required":
			required := stringsArray(merged["required"])
			for _, name := range stringsArray(value) {
				if !slices.Contains(required, name) {
					required = append(required, name)
				}
			}
			merged["required"] = required
		default:
			if _, exists := merged[key]; !exists || key == "const" || key == "enum" || key == "type" {
				merged[key] = value
			}
		}
	}
	return merged
}

// normalize inlines references and composition into plain alternatives:
// the result contains no $ref, allOf or oneOf, and anyOf only as a node
// of complete alternatives.
func (b openAIStrictBuilder) normalize(node M, stack []string) (M, error) {
	node = workflowClone(node)
	if ref := str(node, "$ref"); ref != "" {
		if slices.Contains(stack, ref) {
			return nil, errors.New("recursive schema")
		}
		target, err := b.resolve(ref)
		if err != nil {
			return nil, err
		}
		delete(node, "$ref")
		resolved, err := b.normalize(target, append(stack, ref))
		if err != nil {
			return nil, err
		}
		for key, value := range node {
			if key == "description" || key == "title" {
				resolved[key] = value
			}
		}
		node = resolved
	}
	// An alternative limited to exactly its required fields (for example
	// {"required":["review"],"maxProperties":1}) admits no other property.
	if limit, ok := node["maxProperties"].(float64); ok && node["properties"] != nil {
		if required := stringsArray(node["required"]); len(required) == int(limit) {
			fields := M{}
			for _, name := range required {
				if field, exists := obj(node, "properties")[name]; exists {
					fields[name] = field
				}
			}
			node["properties"] = fields
		}
	}
	for _, key := range []string{"$defs", "definitions", "$schema", "$id", "title", "default", "examples", "not", "if", "then", "else", "dependentRequired", "dependentSchemas", "patternProperties", "propertyNames", "unevaluatedProperties", "contains", "prefixItems", "uniqueItems", "minProperties", "maxProperties"} {
		delete(node, key)
	}
	if branches := workflowRecords(node["allOf"]); len(branches) > 0 {
		delete(node, "allOf")
		for _, branch := range branches {
			normalized, err := b.normalize(branch, stack)
			if err != nil {
				return nil, err
			}
			if alternatives := workflowRecords(normalized["anyOf"]); len(alternatives) > 0 {
				if node["anyOf"] != nil {
					continue // A second disjunction stays with exact validation.
				}
				node["anyOf"] = alternatives
				delete(normalized, "anyOf")
			}
			node = openAIStrictMergeObject(node, normalized)
		}
	}
	alternatives := append(workflowRecords(node["anyOf"]), workflowRecords(node["oneOf"])...)
	delete(node, "anyOf")
	delete(node, "oneOf")
	if len(alternatives) > 0 {
		structural := false
		for key := range node {
			if key != "description" {
				structural = true
			}
		}
		variants := []M{}
		for _, branch := range alternatives {
			candidate := branch
			if structural {
				candidate = openAIStrictMergeObject(node, branch)
			}
			normalized, err := b.normalize(candidate, stack)
			if err != nil {
				return nil, err
			}
			variants = append(variants, workflowRecords(normalized["anyOf"])...)
			if normalized["anyOf"] == nil {
				variants = append(variants, normalized)
			}
		}
		result := M{"anyOf": variants}
		if description := node["description"]; description != nil {
			result["description"] = description
		}
		return result, nil
	}
	if fields := obj(node, "properties"); len(fields) > 0 {
		normalized := M{}
		for name, field := range fields {
			value, err := b.normalize(obj(M{"f": field}, "f"), stack)
			if err != nil {
				return nil, err
			}
			normalized[name] = value
		}
		node["properties"] = normalized
		if node["type"] == nil {
			node["type"] = "object"
		}
	}
	if items, exists := node["items"]; exists {
		if schema, ok := openAIStrictMap(items); ok {
			value, err := b.normalize(schema, stack)
			if err != nil {
				return nil, err
			}
			node["items"] = value
		}
	}
	return node, nil
}

// freeForm reports a value strict mode cannot describe structurally; it is
// exchanged as a JSON-encoded string.
func openAIStrictFreeForm(node M) bool {
	if node["anyOf"] != nil || node["enum"] != nil || node["const"] != nil {
		return false
	}
	declared := openAIStrictTypes(node)
	types := []string{}
	for _, kind := range declared {
		if kind != "null" {
			types = append(types, kind)
		}
	}
	if len(types) == 0 {
		return len(declared) == 0 && len(obj(node, "properties")) == 0
	}
	if len(types) > 1 {
		return true
	}
	return types[0] == "object" && len(obj(node, "properties")) == 0
}

func openAIStrictNullable(node M) M {
	if alternatives := workflowRecords(node["anyOf"]); len(alternatives) > 0 {
		for _, branch := range alternatives {
			if slices.Equal(openAIStrictTypes(branch), []string{"null"}) {
				return node
			}
		}
		node["anyOf"] = append(alternatives, M{"type": "null"})
		return node
	}
	if node["const"] != nil {
		return M{"anyOf": []M{node, {"type": "null"}}}
	}
	types := openAIStrictTypes(node)
	if len(types) == 0 {
		return M{"anyOf": []M{node, {"type": "null"}}}
	}
	if !slices.Contains(types, "null") {
		node["type"] = append(types, "null")
	}
	if values, ok := node["enum"].([]any); ok && !slices.Contains(values, nil) {
		node["enum"] = append(values, nil)
	}
	return node
}

func openAIStrictNode(node M) M {
	out := M{}
	if description := str(node, "description"); description != "" {
		out["description"] = description
	}
	if openAIStrictFreeForm(node) {
		out["type"] = "string"
		if slices.Contains(openAIStrictTypes(node), "null") {
			out["type"] = []string{"string", "null"}
		}
		hint := openAIStrictJSONHint
		if kinds := openAIStrictTypes(node); slices.Contains(kinds, "object") && !slices.Contains(kinds, "array") {
			hint += " (JSON-объект {...}, не массив)"
		} else if slices.Contains(kinds, "array") && !slices.Contains(kinds, "object") {
			hint += " (JSON-массив [...])"
		}
		out["description"] = strings.TrimSpace(hint + ". " + str(node, "description"))
		return out
	}
	if alternatives := workflowRecords(node["anyOf"]); len(alternatives) > 0 {
		variants := []M{}
		for _, branch := range alternatives {
			variants = append(variants, openAIStrictNode(branch))
		}
		out["anyOf"] = variants
		return out
	}
	for _, key := range []string{"type", "enum", "const"} {
		if value, exists := node[key]; exists {
			out[key] = value
		}
	}
	if out["type"] == nil {
		// Strict mode requires a type even beside const or enum.
		if inferred := openAIStrictLiteralTypes(node); len(inferred) == 1 {
			out["type"], node["type"] = inferred[0], inferred[0]
		} else if len(inferred) > 1 {
			out["type"], node["type"] = inferred, inferred
		}
	}
	types := openAIStrictTypes(node)
	switch {
	case slices.Contains(types, "object") || len(obj(node, "properties")) > 0:
		fields := obj(node, "properties")
		names := make([]string, 0, len(fields))
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		required := stringsArray(node["required"])
		properties := M{}
		for _, name := range names {
			field := openAIStrictNode(obj(M{"f": fields[name]}, "f"))
			if !slices.Contains(required, name) {
				field = openAIStrictNullable(field)
			}
			properties[name] = field
		}
		out["type"] = node["type"]
		if out["type"] == nil {
			out["type"] = "object"
		}
		out["properties"], out["required"], out["additionalProperties"] = properties, names, false
	case slices.Contains(types, "array"):
		items, _ := openAIStrictMap(node["items"])
		out["items"] = openAIStrictNode(items)
		for _, key := range []string{"minItems", "maxItems"} {
			if value, exists := node[key]; exists {
				out[key] = value
			}
		}
	case slices.Contains(types, "string"):
		for _, key := range []string{"pattern", "minLength", "maxLength"} {
			if value, exists := node[key]; exists {
				out[key] = value
			}
		}
		if format := str(node, "format"); openAIStrictFormats[format] {
			out["format"] = format
		}
	case slices.Contains(types, "integer") || slices.Contains(types, "number"):
		for _, key := range []string{"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"} {
			if value, exists := node[key]; exists {
				out[key] = value
			}
		}
	}
	return out
}

// Documented strict-mode limits; a larger schema keeps the ordinary format.
func openAIStrictWithinLimits(schema M) bool {
	properties, enums, text := 0, 0, 0
	var walk func(any, int) bool
	walk = func(value any, depth int) bool {
		node, ok := value.(map[string]any)
		if !ok {
			return true
		}
		if fields, ok := node["properties"].(map[string]any); ok {
			depth++
			if depth > 10 {
				return false
			}
			properties += len(fields)
			for name, field := range fields {
				text += len(name)
				if !walk(field, depth) {
					return false
				}
			}
		}
		if values, ok := node["enum"].([]any); ok {
			enums += len(values)
			for _, item := range values {
				text += len(fmt.Sprint(item))
			}
		}
		if constant, ok := node["const"]; ok {
			text += len(fmt.Sprint(constant))
		}
		for _, key := range []string{"items", "anyOf"} {
			switch child := node[key].(type) {
			case map[string]any:
				if !walk(child, depth) {
					return false
				}
			case []any:
				for _, item := range child {
					if !walk(item, depth) {
						return false
					}
				}
			}
		}
		return true
	}
	return walk(openAIStrictClone(schema), 0) && properties <= 5000 && enums <= 1000 && text <= 120000
}

// openAIStrictSchema returns the strict wire schema, or false when the
// schema cannot be expressed or was already refused by the provider.
func openAIStrictSchema(raw json.RawMessage) (json.RawMessage, bool) {
	var root M
	if json.Unmarshal(raw, &root) != nil {
		return nil, false
	}
	builder := openAIStrictBuilder{root: root}
	normalized, err := builder.normalize(root, nil)
	if err != nil || normalized["anyOf"] != nil {
		return nil, false // Strict mode needs an object root.
	}
	strict := openAIStrictNode(normalized)
	if strict["type"] != "object" || !openAIStrictWithinLimits(strict) {
		return nil, false
	}
	encoded := workflowJSON(strict)
	if _, rejected := openAIStrictRejected.Load(hash(string(encoded))); rejected {
		return nil, false
	}
	return encoded, true
}

func openAIStrictReject(schema json.RawMessage) {
	openAIStrictRejected.Store(hash(string(schema)), true)
}

type openAIStrictDecoder struct {
	schema M
}

// newOpenAIStrictDecoder takes the unwrapped decision schema, i.e. the
// value the response field (or the whole answer) must satisfy.
func newOpenAIStrictDecoder(raw json.RawMessage) (*openAIStrictDecoder, error) {
	var root M
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	normalized, err := openAIStrictBuilder{root: root}.normalize(root, nil)
	if err != nil {
		return nil, err
	}
	return &openAIStrictDecoder{schema: normalized}, nil
}

func (d *openAIStrictDecoder) resolve(value M) (M, error) {
	decoded, _ := openAIStrictDecode(map[string]any(value), d.schema).(map[string]any)
	if decoded == nil {
		return value, nil
	}
	return M(decoded), nil
}

func openAIStrictAllowsNull(node M) bool {
	if slices.Contains(openAIStrictTypes(node), "null") {
		return true
	}
	if values, ok := node["enum"].([]any); ok && slices.Contains(values, nil) {
		return true
	}
	for _, branch := range workflowRecords(node["anyOf"]) {
		if openAIStrictAllowsNull(branch) {
			return true
		}
	}
	return false
}

func openAIStrictDecode(value any, node M) any {
	if value == nil {
		return nil
	}
	if openAIStrictFreeForm(node) {
		text, ok := value.(string)
		if !ok {
			return value
		}
		trimmed := strings.TrimSpace(text)
		if slices.Contains(openAIStrictTypes(node), "string") && !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
			return value
		}
		var decoded any
		if json.Unmarshal([]byte(trimmed), &decoded) != nil {
			return value
		}
		return decoded
	}
	if alternatives := workflowRecords(node["anyOf"]); len(alternatives) > 0 {
		var fallback any
		for _, branch := range alternatives {
			candidate := openAIStrictDecode(openAIStrictClone(value), branch)
			if openAIStrictValid(branch, candidate) {
				return candidate
			}
			if fallback == nil && openAIStrictKindMatches(value, branch) {
				fallback = candidate
			}
		}
		if fallback != nil {
			return fallback
		}
		return value
	}
	if object, ok := openAIStrictMap(value); ok {
		value = map[string]any(object)
	}
	switch typed := value.(type) {
	case map[string]any:
		fields := obj(node, "properties")
		required := stringsArray(node["required"])
		for name, item := range typed {
			field := obj(M{"f": fields[name]}, "f")
			if item == nil && !slices.Contains(required, name) && !openAIStrictAllowsNull(field) {
				delete(typed, name)
				continue
			}
			typed[name] = openAIStrictDecode(item, field)
		}
		return typed
	case []any:
		items, _ := openAIStrictMap(node["items"])
		for index, item := range typed {
			typed[index] = openAIStrictDecode(item, items)
		}
		return typed
	}
	return value
}

func openAIStrictKindMatches(value any, node M) bool {
	types := openAIStrictTypes(node)
	if _, ok := openAIStrictMap(value); ok {
		return slices.Contains(types, "object") || len(obj(node, "properties")) > 0
	}
	switch value.(type) {
	case map[string]any:
		return slices.Contains(types, "object") || len(obj(node, "properties")) > 0
	case []any:
		return slices.Contains(types, "array")
	}
	return len(types) == 0
}

func openAIStrictClone(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var copied any
	if json.Unmarshal(encoded, &copied) != nil {
		return value
	}
	return copied
}

func openAIStrictValid(schema M, value any) bool {
	compiled, err := workflowCompileSchema(schema)
	return err == nil && compiled.Validate(openAIStrictClone(value)) == nil
}

func openAIStrictLiteralTypes(node M) []string {
	values := []any{}
	if constant, exists := node["const"]; exists {
		values = append(values, constant)
	}
	if list, ok := node["enum"].([]any); ok {
		values = append(values, list...)
	}
	types := []string{}
	for _, value := range values {
		kind := ""
		switch typed := value.(type) {
		case string:
			kind = "string"
		case bool:
			kind = "boolean"
		case nil:
			kind = "null"
		case float64:
			kind = "number"
			if typed == float64(int64(typed)) {
				kind = "integer"
			}
		case json.Number:
			kind = "number"
		}
		if kind != "" && !slices.Contains(types, kind) {
			types = append(types, kind)
		}
	}
	return types
}

// Schema nodes may be plain decoded maps or M values built by this file.
func openAIStrictMap(value any) (M, bool) {
	switch typed := value.(type) {
	case M:
		return typed, true
	case map[string]any:
		return M(typed), true
	}
	return nil, false
}
