package server

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var (
	chatEmailPattern = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`)
	chatLinkPattern  = regexp.MustCompile(`https?://[^\s<>"'()\[\]{}]+`)
)

// workflowSchemaProblem explains a contract violation in terms the planner can
// fix on its next turn: the failing argument path and the violated rule.
func workflowSchemaProblem(definition, value M) string {
	schema, err := workflowCompileSchema(definition)
	if err != nil {
		return "схема инструмента недоступна"
	}
	err = schema.Validate(map[string]any(workflowClone(value)))
	if err == nil {
		return ""
	}
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return bounded(err.Error(), 600)
	}
	problems := []string{}
	printer := message.NewPrinter(language.English)
	var collect func(*jsonschema.ValidationError)
	collect = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			path := "/" + strings.Join(e.InstanceLocation, "/")
			problems = append(problems, fmt.Sprintf("%s%s: %s", path, workflowSchemaActualType(value, e.InstanceLocation), e.ErrorKind.LocalizedString(printer)))
			return
		}
		// A discriminated union describes different block types, not multiple
		// faults in the same block. Report the matching type's actual failure.
		switch e.ErrorKind.(type) {
		case *kind.AnyOf, *kind.OneOf:
			matching := []*jsonschema.ValidationError{}
			for _, cause := range e.Causes {
				if !workflowSchemaDiscriminatorMismatch(cause, e.InstanceLocation) {
					matching = append(matching, cause)
				}
			}
			if len(matching) == 0 {
				problems = append(problems, "/"+strings.Join(e.InstanceLocation, "/")+workflowSchemaActualType(value, e.InstanceLocation)+": discriminator does not match any allowed variant; use the type from input_schema")
				return
			}
			if len(matching) == 1 {
				collect(matching[0])
				return
			}
		}
		for _, cause := range e.Causes {
			collect(cause)
		}
	}
	collect(invalid)
	if len(problems) == 0 {
		return bounded(err.Error(), 600)
	}
	if len(problems) > 6 {
		problems = append(problems[:6], fmt.Sprintf("ещё %d", len(problems)-6))
	}
	return bounded(strings.Join(problems, "; "), 900)
}

func workflowSchemaDiscriminatorMismatch(e *jsonschema.ValidationError, location []string) bool {
	_, constant := e.ErrorKind.(*kind.Const)
	_, enum := e.ErrorKind.(*kind.Enum)
	if (constant || enum) && len(e.InstanceLocation) == len(location)+1 && slices.Equal(e.InstanceLocation[:len(location)], location) {
		switch e.InstanceLocation[len(location)] {
		case "type", "kind", "action":
			return true
		}
	}
	for _, cause := range e.Causes {
		if workflowSchemaDiscriminatorMismatch(cause, location) {
			return true
		}
	}
	return false
}

// Show the actual discriminator, never document text or unrelated values.
func workflowSchemaActualType(value M, location []string) string {
	var current any = value
	actual := ""
	for depth := 0; depth <= len(location); depth++ {
		if row, ok := current.(M); ok {
			if name, ok := row["type"].(string); ok {
				actual = bounded(name, 60)
			}
		}
		if row, ok := current.(map[string]any); ok {
			if name, ok := row["type"].(string); ok {
				actual = bounded(name, 60)
			}
		}
		if depth == len(location) {
			break
		}
		switch node := current.(type) {
		case M:
			current = node[location[depth]]
		case map[string]any:
			current = node[location[depth]]
		case []any:
			i, err := strconv.Atoi(location[depth])
			if err != nil || i < 0 || i >= len(node) {
				return ""
			}
			current = node[i]
		case []M:
			i, err := strconv.Atoi(location[depth])
			if err != nil || i < 0 || i >= len(node) {
				return ""
			}
			current = node[i]
		default:
			return ""
		}
	}
	if actual != "" {
		return fmt.Sprintf(" (type=%q)", actual)
	}
	return ""
}

// The goal review guards authority and task scope. A standalone read-only
// start without an object or history reference defers it to the first action
// with external effects; the completion review still checks the final answer.
func (q *request) chatGoalReviewRequired(phase string, original, understanding, decision M, catalog []M) bool {
	if phase != "interpret" || len(intArray(understanding["context_message_indexes"])) > 0 || len(obj(original, "object_context")) > 0 {
		return true
	}
	calls := []M{decision}
	if decision["action"] == "parallel" {
		calls = workflowRecords(decision["calls"])
	}
	if (decision["action"] == "call" || decision["action"] == "parallel") && chatCallsHaveSideEffects(calls, catalog) {
		return true
	}
	if decision["action"] == "answer" {
		// A final answer at interpretation time has no later action to defer to.
		return true
	}
	return len(q.rows(`SELECT 1 FROM chat_task_states WHERE request_id=$1 AND parent_request_id IS NOT NULL`, original["id"])) > 0
}

func chatCallsHaveSideEffects(calls, catalog []M) bool {
	effects := map[string]bool{}
	for _, tool := range catalog {
		effects[str(tool, "id")] = boolean(tool, "side_effects")
	}
	for _, call := range calls {
		id := str(call, "tool_id")
		if args := obj(call, "arguments"); args["context_patch"] != nil && str(args, "context_id") != "" {
			return true
		}
		if known, ok := effects[id]; !ok || known {
			// Unknown tools fail preflight anyway; treat them conservatively.
			return true
		}
	}
	return false
}

// chatUngroundedLink returns the first absolute link in an answer that occurs
// neither in the user's material nor in the actual tool results of this run.
func chatUngroundedLink(answer string, original M, observations []M, extra ...string) string {
	links := chatLinkPattern.FindAllString(answer, -1)
	if len(links) == 0 {
		return ""
	}
	corpus := []any{original["query"], original["history"], original["object_context"], original["attachments"], original["user_updates"], extra}
	for _, observation := range observations {
		corpus = append(corpus, observation["result"], observation["arguments"])
	}
	text, _ := llmUserContent(corpus)
	text = strings.ReplaceAll(text, `&`, "&")
	for _, link := range links {
		link = strings.TrimRight(link, ".,;:!?»")
		if strings.Contains(text, link) {
			continue
		}
		// Relative download addresses may be shown with the server host.
		if parsed, err := url.Parse(link); err == nil && parsed.Path != "" && parsed.Path != "/" {
			tail := parsed.EscapedPath()
			if parsed.RawQuery != "" {
				tail += "?" + parsed.RawQuery
			}
			if strings.Contains(text, tail) || strings.Contains(text, parsed.Path) {
				continue
			}
		}
		return link
	}
	return ""
}

var chatDigestPriority = map[string]int{"id": 1, "status": 2, "state": 3, "title": 4, "name": 5, "filename": 6, "download_url": 7, "url": 8, "count": 9, "total": 10, "error": 11, "message": 12, "revision": 13}

// chatObservationDigest keeps identifiers, states and sizes of a stored result
// visible after its body is replaced by a reader pointer. It is deterministic
// and never paraphrases source text.
func chatObservationDigest(value any) any {
	// Start deeper (fewer nested levels) until the digest fits its small budget.
	for start := 0; start <= 2; start++ {
		if digest := chatDigest(value, start); len(workflowJSON(digest)) <= 2000 {
			return digest
		}
	}
	return M{"bytes": len(workflowJSON(value))}
}

func chatDigest(value any, depth int) any {
	switch x := value.(type) {
	case M:
		return chatDigestMap(x, depth)
	case map[string]any:
		return chatDigestMap(M(x), depth)
	case []M:
		items := make([]any, len(x))
		for i, item := range x {
			items[i] = item
		}
		return chatDigestList(items, depth)
	case []any:
		return chatDigestList(x, depth)
	case string:
		return bounded(x, 160)
	default:
		return value
	}
}

func chatDigestMap(record M, depth int) M {
	keys := make([]string, 0, len(record))
	for key := range record {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := chatDigestPriority[keys[i]], chatDigestPriority[keys[j]]
		if a == 0 {
			a = 100
		}
		if b == 0 {
			b = 100
		}
		if a != b {
			return a < b
		}
		return keys[i] < keys[j]
	})
	out := M{}
	limit := 16
	if depth > 0 {
		limit = 8
	}
	for _, key := range keys {
		if len(out) >= limit {
			out["_omitted_fields"] = len(keys) - limit
			break
		}
		switch child := record[key].(type) {
		case nil:
			continue
		case M, map[string]any, []M, []any:
			if depth >= 2 {
				out[key] = M{"stored": true, "bytes": len(workflowJSON(child))}
				continue
			}
			out[key] = chatDigest(child, depth+1)
		case string:
			out[key] = bounded(child, 160)
		default:
			out[key] = child
		}
	}
	return out
}

func chatDigestList(items []any, depth int) M {
	out := M{"count": len(items)}
	if depth >= 2 || len(items) == 0 {
		return out
	}
	first := []any{}
	for _, item := range items[:min(3, len(items))] {
		first = append(first, chatDigest(item, depth+1))
	}
	out["first"] = first
	return out
}
