package server

import (
	"sort"
	"strings"
	"time"
)

func toolTimeLiteralField(key string, value any) bool {
	if key == "id" || key == "ids" || key == "key" || key == "etag" || key == "token" || strings.HasSuffix(key, "_id") || strings.HasSuffix(key, "_ids") || strings.HasSuffix(key, "_uid") || strings.HasSuffix(key, "_key") {
		return true
	}
	switch key {
	case "input_schema", "output_schema", "parameters_schema", "context_schema", "examples":
		return true
	case "text", "body", "content", "description", "summary", "title", "instructions", "llm_instructions", "code":
		_, prose := value.(string)
		return prose
	}
	return false
}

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
			if toolTimeLiteralField(key, item) {
				out[key] = item
			} else {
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

// Deduplicate by local calendar date rather than repeat metadata for every busy
// interval. Weekdays are computed by the server, not inferred from prose by LLM.
func toolCalendarDates(value any, location *time.Location, language string) []M {
	dates := map[string]time.Time{}
	var walk func(any)
	walk = func(value any) {
		switch v := value.(type) {
		case time.Time:
			local := v.In(location)
			dates[local.Format("2006-01-02")] = local
		case *time.Time:
			if v != nil {
				walk(*v)
			}
		case string:
			if instant, err := time.Parse(time.RFC3339Nano, v); err == nil {
				walk(instant)
			} else if date, err := time.ParseInLocation("2006-01-02", v, location); err == nil {
				dates[v] = date
			}
		case M:
			for key, item := range v {
				if !toolTimeLiteralField(key, item) {
					walk(item)
				}
			}
		case map[string]any:
			walk(M(v))
		case []M:
			for _, item := range v {
				walk(item)
			}
		case []any:
			for _, item := range v {
				walk(item)
			}
		case []string:
			for _, item := range v {
				walk(item)
			}
		}
	}
	walk(value)
	keys := []string{}
	for date := range dates {
		keys = append(keys, date)
	}
	sort.Strings(keys)
	weekdays := []string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}
	if language == "en" {
		weekdays = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	} else if language == "zh" {
		weekdays = []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
	}
	out := []M{}
	for _, date := range keys {
		if len(out) == 64 {
			break
		}
		out = append(out, M{"date": date, "weekday": weekdays[dates[date].Weekday()]})
	}
	return out
}

func (q *request) toolTimeOutput(value any) any {
	return toolTimeValue(value, q.now().Location())
}

func (q *request) toolTimeContext(env M) {
	context := obj(env, "context")
	var location *time.Location
	for _, key := range []string{"tool_result", "address_book", "created_task", "created_assignment", "review_answer", "mail_delivery"} {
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
	language := q.responseLanguage()
	out := make([]M, len(rows))
	for i, row := range rows {
		out[i] = workflowClone(row)
		out[i]["result"] = toolTimeValue(row["result"], location)
		out[i]["timezone"] = location.String()
		out[i]["calendar_dates"] = toolCalendarDates(out[i]["result"], location, language)
	}
	return chatModelObservations(out, q.chatCompactionWindow(q.llmRoute("chat_tools")))
}

func (q *request) chatTimeInput(input M) M {
	now := q.now()
	input["timezone"], input["now"] = now.Location().String(), now.Format(time.RFC3339)
	input["automation_rules"] = M{"outgoing_mail_to_drafts": q.outgoingMailDraftOnly()}
	// Highlight actual user review decisions separately from arbitrary source
	// prose and third-party replies. Keep their exact question and answer bound.
	decisions := []M{}
	for _, observation := range workflowRecords(input["observations"]) {
		answer := obj(observation, "result")
		if observation["tool_id"] == "core.review" && observation["status"] == "COMPLETED" && (answer["status"] == "APPROVED" || answer["status"] == "REJECTED") {
			decisions = append(decisions, M{"question": observation["arguments"], "answer": answer})
		}
	}
	if len(decisions) > 0 {
		input["user_decisions"] = decisions
	}
	return input
}
