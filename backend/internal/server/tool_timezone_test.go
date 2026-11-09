package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestToolResultsUseConfiguredTimezoneAcrossCatalog(t *testing.T) {
	location := must(time.LoadLocation("Europe/Moscow"))
	instant := "2026-11-05T12:30:00.123Z"
	local := "2026-11-05T15:30:00.123+03:00"
	for _, tool := range []string{"core.calendar.common_slots", "core.create_task", "core.address_book.search", "core.people.wait", "synthetic_plugin:lookup", "function:synthetic"} {
		source := M{"tool_id": tool, "slots": []M{{"start": instant, "end": "2026-11-05T13:30:00Z"}}, "custom_event_time": instant, "nested": M{"due_at": instant}, "content": M{"starts_at": instant}, "selected_ids": []string{instant}, "external_id": instant, "body": instant, "text": "Источник содержит " + instant, "output_schema": M{"const": instant}, "examples": []M{{"start": instant}}}
		before := hash(source)
		result := toolTimeValue(source, location).(M)
		if result["custom_event_time"] != local || obj(result, "nested")["due_at"] != local || obj(result, "content")["starts_at"] != local || workflowRecords(result["slots"])[0]["start"] != local {
			t.Fatal("tool-specific output bypassed the shared timezone boundary", tool, result)
		}
		if result["external_id"] != instant || stringsArray(result["selected_ids"])[0] != instant || result["body"] != instant || result["text"] != source["text"] || hash(result["output_schema"]) != hash(source["output_schema"]) || hash(result["examples"]) != hash(source["examples"]) || hash(source) != before {
			t.Fatal("time presentation rewrote identifiers, evidence, contracts or source data", tool)
		}
		original, converted := must(time.Parse(time.RFC3339Nano, instant)), must(time.Parse(time.RFC3339Nano, local))
		if !original.Equal(converted) {
			t.Fatal("timezone conversion changed the actual instant")
		}
	}
	for _, tc := range []struct{ zone, input, want string }{
		{"Europe/Moscow", "2026-11-05T22:30:00Z", "2026-11-06T01:30:00+03:00"},
		{"America/New_York", "2026-07-01T12:30:00Z", "2026-07-01T08:30:00-04:00"},
		{"America/New_York", "2026-12-01T12:30:00Z", "2026-12-01T07:30:00-05:00"},
		{"UTC", "2026-11-05T15:30:00+03:00", "2026-11-05T12:30:00Z"},
	} {
		actual := toolTimeValue(tc.input, must(time.LoadLocation(tc.zone)))
		if actual != tc.want {
			t.Fatal("date boundary or seasonal offset ignored", tc, actual)
		}
	}
}

func TestDynamicChatToolTimezoneNeedsNoModelConversion(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	id := newID()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_timezone_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": "https://calendar.example.test/ews", "primary_smtp_address": "owner@example.test"}})
		availability := M{"start": "2026-11-05T12:30:00Z", "end": "2026-11-05T13:30:00Z", "checked_at": time.Now().Format(time.RFC3339), "complete": true, "participants": []M{syntheticWorkingPerson("owner@example.test", syntheticWorkingHours(-180, "Weekday", 540, 1080))}}
		q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2)`, "calendar-availability:"+id, workflowJSON(availability))
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["timezone"] != "Europe/Moscow" || !strings.HasSuffix(str(input, "now"), "+03:00") {
			t.Error("execution context ignores the selected timezone")
		}
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.tools.search", "arguments": M{"query": "core.calendar.common_slots"}}
		}
		if len(observations) == 1 {
			return M{"action": "call", "tool_id": "core.calendar.common_slots", "arguments": M{"availability_id": id, "duration_minutes": 60, "statuses": []string{"free"}}}
		}
		slot := workflowRecords(obj(observations[1], "result")["slots"])[0]
		if slot["start"] != "2026-11-05T15:30:00+03:00" || slot["end"] != "2026-11-05T16:30:00+03:00" || observations[1]["timezone"] != "Europe/Moscow" {
			t.Error("model is still required to convert UTC", slot)
		}
		return M{"action": "answer", "answer": fmt.Sprint(slot["start"], " — ", slot["end"], " (", observations[1]["timezone"], ")")}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Покажи свободный интервал из сохранённой проверки " + id + " в моей таймзоне"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "15:30:00+03:00") {
		t.Fatal("localized tool result did not reach the answer", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		for _, run := range q.wfRows(`SELECT input,output FROM wf_runs WHERE object_type='chat' AND object_id=$1`, turn["id"]) {
			if obj(run, "input")["timezone"] != "Europe/Moscow" {
				t.Error("a tool/plugin invocation has no timezone context")
			}
			if value := obj(obj(run, "output"), "context")["tool_result"]; value != nil && obj(M{"v": value}, "v")["slots"] != nil {
				if workflowRecords(obj(M{"v": value}, "v")["slots"])[0]["start"] != "2026-11-05T15:30:00+03:00" {
					t.Error("saved workflow tool output retained UTC")
				}
			}
		}
	})
}

func TestToolResultPagesLocalizeBeforePagination(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), id)
	policyJob(t, s, func(q *request) {
		// Simulate a completed result stored by an older server or an external plugin.
		source := M{"tool_result": M{"custom_event_time": "2026-11-05T12:30:00Z", "body": "2026-11-05T12:30:00Z", "records": strings.Repeat("Тестовые данные. ", 100)}}
		q.wfExec(`UPDATE wf_runs SET output=jsonb_set(output,'{context}',$2::jsonb) WHERE id=$1`, id, workflowJSON(source))
		run := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, id)
		serialized, offset, pages := "", 0, 0
		for {
			env := M{"context": M{}}
			state, _ := q.workflowExecutionTool(workflowNode{Type: "core.execution.result", Parameters: M{"run_id": id, "offset": offset, "limit": 100}}, env, M{}, run)
			page := obj(obj(env, "context"), "tool_result")
			if state != "COMPLETED" || page["timezone"] != "Europe/Moscow" {
				t.Fatal("paged tool result lost its timezone", page)
			}
			serialized += str(page, "text")
			pages++
			if page["next_offset"] == nil {
				break
			}
			offset = int(num(page, "next_offset"))
		}
		if !strings.Contains(serialized, `"custom_event_time":"2026-11-05T15:30:00+03:00"`) || !strings.Contains(serialized, `"body":"2026-11-05T12:30:00Z"`) {
			t.Fatal("page serialization retained UTC or rewrote source prose", serialized)
		}
		if pages < 3 || obj(source, "tool_result")["custom_event_time"] != "2026-11-05T12:30:00Z" {
			t.Fatal("paging bypassed conversion or mutated the stored original")
		}
	})
}
