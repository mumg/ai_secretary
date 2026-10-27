package server

import (
	"strings"
	"time"
)

// Convert structured instants once at the shared tool-result boundary. Source
// prose, code and tool contracts remain evidence, not text to be rewritten.
func toolTimeValue(value any, location *time.Location) any {
	switch v := value.(type) {
	case time.Time:
		return v.In(location)
	case *time.Time:
		if v == nil {
			return v
		}
		converted := v.In(location)
		return &converted
	case string:
		if instant, err := time.Parse(time.RFC3339Nano, v); err == nil {
			return instant.In(location).Format(time.RFC3339Nano)
		}
		return v
	case M:
		if v == nil {
			return v
		}
		out := M{}
		for key, item := range v {
			if key == "id" || key == "ids" || key == "key" || key == "etag" || key == "token" || strings.HasSuffix(key, "_id") || strings.HasSuffix(key, "_ids") || strings.HasSuffix(key, "_uid") || strings.HasSuffix(key, "_key") {
				out[key] = item
				continue
			}
			switch key {
			case "input_schema", "output_schema", "parameters_schema", "context_schema", "examples":
				out[key] = item
			case "text", "body", "content", "description", "summary", "title", "instructions", "llm_instructions", "code":
				if _, prose := item.(string); prose {
					out[key] = item
				} else {
					out[key] = toolTimeValue(item, location)
				}
			default:
				out[key] = toolTimeValue(item, location)
			}
		}
		return out
	case map[string]any:
		return toolTimeValue(M(v), location)
	case []M:
		if v == nil {
			return v
		}
		out := make([]M, len(v))
		for i, item := range v {
			out[i] = toolTimeValue(item, location).(M)
		}
		return out
	case []any:
		if v == nil {
			return v
		}
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = toolTimeValue(item, location)
		}
		return out
	case []string:
		if v == nil {
			return v
		}
		out := make([]string, len(v))
		for i, item := range v {
			out[i] = toolTimeValue(item, location).(string)
		}
		return out
	default:
		return value
	}
}

func (q *request) toolTimeOutput(value any) any {
	return toolTimeValue(value, q.now().Location())
}

func (q *request) toolTimeContext(env M) {
	context := obj(env, "context")
	var location *time.Location
	for _, key := range []string{"tool_result", "address_book", "created_task", "created_assignment", "review_answer"} {
		if value, exists := context[key]; exists {
			if location == nil {
				location = q.now().Location()
			}
			context[key] = toolTimeValue(value, location)
		}
	}
	if location != nil {
		env["timezone"] = location.String()
	}
}

func (q *request) toolModelObservations(rows []M) []M {
	location := q.now().Location()
	out := make([]M, len(rows))
	for i, row := range rows {
		out[i] = workflowClone(row)
		out[i]["result"] = toolTimeValue(row["result"], location)
		out[i]["timezone"] = location.String()
	}
	return chatModelObservations(out)
}

func (q *request) chatTimeInput(input M) M {
	now := q.now()
	input["timezone"], input["now"] = now.Location().String(), now.Format(time.RFC3339)
	return input
}
