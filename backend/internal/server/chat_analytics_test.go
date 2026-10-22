package server

import (
	"fmt"
	"github.com/mumg/ai_secretary/backend/internal/store"
	"strings"
	"testing"
	"time"
)

func analyticsPlan(entity, operation string) M {
	return M{"entity": entity, "operation": operation, "topic": "", "sender": "", "direction": "any", "date_from": "", "date_to": "", "group_by": "none", "question": "", "offset": 0}
}

func TestChatAnalyticsFullCountsAndSenderFilters(t *testing.T) {
	s := testServer(t)
	tag := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic project"}, 201).(map[string]any))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "analytic-mail", "label": "Synthetic mail", "source_type": "imap", "enabled": false, "credential": "synthetic", "tag_ids": []any{}}, 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "analytic-private", "label": "Synthetic private", "source_type": "imap", "enabled": false, "credential": "synthetic", "tag_ids": []any{tag["id"]}}, 201)
	policyJob(t, s, func(q *request) {
		defer func() {
			if v := recover(); v != nil {
				t.Errorf("analytics failure: %v", v)
				panic(v)
			}
		}()
		for i := 0; i < 57; i++ {
			q.createEvent(M{"content_hash": store.UUID(), "source_id": "analytic-mail", "source_type": "imap", "external_id": fmt.Sprint("analytic-", i), "event_type": "email", "direction": "INCOMING", "author": "sender@example.test", "participants": []M{{"role": "from", "name": "Андрей Примеров", "address": "sender@example.test"}}, "subject": "Синтетическая проверка", "body": "Нейтральное письмо", "occurred_at": time.Date(2026, 10, 30, 23, 59, 0, 0, time.UTC)})
		}
		for i, source := range []string{"analytic-mail", "analytic-private"} {
			q.createEvent(M{"content_hash": store.UUID(), "source_id": source, "source_type": "imap", "external_id": fmt.Sprint("extra-", i), "event_type": "email", "direction": "INCOMING", "author": "other@example.test", "participants": []M{{"role": "to", "name": "Андрей Примеров", "address": "sender@example.test"}}, "subject": "Постороннее письмо", "body": "Андрей Примеров упомянут в тексте", "occurred_at": time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)})
		}
		plan := analyticsPlan("emails", "count")
		plan["sender"] = "Примеров Андрей"
		plan["direction"] = "incoming"
		plan["date_from"] = "2026-07-01"
		plan["date_to"] = "2026-10-30"
		m := M{"all_projects": true}
		result := q.chatAnalyticsExecute(m, plan)
		if !strings.Contains(str(result, "answer"), "**57**") {
			t.Fatal(result)
		}
		plan["operation"] = "list"
		result = q.chatAnalyticsExecute(m, plan)
		if len(workflowRecords(result["references"])) != 50 || !strings.Contains(str(result, "answer"), "1–50 из 57") {
			t.Fatal(result)
		}
		plan["offset"] = 50
		result = q.chatAnalyticsExecute(m, plan)
		if len(workflowRecords(result["references"])) != 7 || !strings.Contains(str(result, "answer"), "51–57 из 57") {
			t.Fatal(result)
		}
		plan = analyticsPlan("emails", "count")
		if answer := str(q.chatAnalyticsExecute(M{}, plan), "answer"); !strings.Contains(answer, "**58**") {
			t.Fatal(answer)
		}
		if answer := str(q.chatAnalyticsExecute(m, plan), "answer"); !strings.Contains(answer, "**59**") {
			t.Fatal(answer)
		}
		plan["operation"] = "group"
		plan["group_by"] = "day"
		if answer := str(q.chatAnalyticsExecute(m, plan), "answer"); !strings.Contains(answer, "2026-10-30: **57**") || !strings.Contains(answer, "2026-10-31: **2**") {
			t.Fatal(answer)
		}
		plan["sender"] = "x' OR true --"
		plan["operation"] = "count"
		if answer := str(q.chatAnalyticsExecute(m, plan), "answer"); !strings.Contains(answer, "**0**") {
			t.Fatal(answer)
		}
	})
}

func TestChatAnalyticsMeetingDeduplicationAndRouting(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/analytic-meetings", M{"label": "Synthetic meetings"}, 200)
	policyJob(t, s, func(q *request) {
		defer func() {
			if v := recover(); v != nil {
				t.Errorf("analytics failure: %v", v)
				panic(v)
			}
		}()
		var parent string
		for i := 0; i < 4; i++ {
			event := q.createEvent(M{"content_hash": store.UUID(), "source_id": "analytic-meetings", "source_type": "external_tasks", "external_id": fmt.Sprint("result-", i), "event_type": "meeting_transcript", "body": "Synthetic transcript", "occurred_at": time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)})
			id := store.UUID()
			start := time.Date(2026, 10, 30, 23, 59, 0, 0, time.UTC)
			summary := "Synthetic summary"
			var calendar, parentID any
			if i == 0 {
				parent = id
				calendar = store.UUID()
				q.exec(`INSERT INTO meetings(id,source_id,external_uid,source_event_id,title,starts_at,ends_at,all_day,attendees,status,method,last_event_at) VALUES($1,'analytic-meetings','synthetic-calendar',$2,'Диагностика синтетических навыков',$3,$3,false,'[]','CONFIRMED','REQUEST',$3)`, calendar, event["id"], start)
			}
			if i == 1 {
				parentID = parent
			}
			if i == 2 {
				summary = ""
			}
			if i == 3 {
				start = time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
			}
			q.exec(`INSERT INTO meeting_results(id,source_id,transcript_id,event_session_id,source_event_id,calendar_meeting_id,parent_result_id,title,starts_at,ends_at,mts_link_keys,transcript_status,summary,decisions,agreements) VALUES($1,'analytic-meetings',$2,$2,$3,$4,$5,'Диагностика синтетических навыков',$6,$6,'[]','READY',$7,'[]','[]')`, id, fmt.Sprint(i), event["id"], calendar, parentID, start, summary)
		}
		plan := analyticsPlan("meeting_summaries", "count")
		if answer := str(q.chatAnalyticsExecute(M{"all_projects": true}, plan), "answer"); !strings.Contains(answer, "**2**") {
			t.Fatal(answer)
		}
		plan["operation"] = "list"
		res := q.chatAnalyticsExecute(M{"all_projects": true}, plan)
		for _, r := range workflowRecords(res["references"]) {
			if !validUUID(str(r, "id")) || r["kind"] != "event" {
				t.Fatal(r)
			}
		}
		plan = analyticsPlan("meetings", "count")
		plan["topic"] = "диагностика синтетических навыков"
		plan["date_from"] = "2026-07-01"
		plan["date_to"] = "2026-10-30"
		if answer := str(q.chatAnalyticsExecute(M{"all_projects": true}, plan), "answer"); !strings.Contains(answer, "**2**") {
			t.Fatal(answer)
		}
	})
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		if input["classification_only"] == true {
			return M{"category": "analytics"}
		}
		if input["current_date"] == nil || input["candidates"] != nil || input["workflow_inventory"] != nil {
			t.Fatal("Analytics routed to retrieval or workflow editor", input)
		}
		return analyticsPlan("meeting_summaries", "count")
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"all_projects": true}, 201).(map[string]any))
	turn := chatWorkflowTurn(t, s, session, "Сколько резюме собраний в базе?")
	if !strings.Contains(str(turn, "answer"), "**2**") || calls != 2 {
		t.Fatal(turn, calls)
	}
}
