package server

import (
	"slices"
	"strings"
	"testing"
)

func TestChatCalendarRejectsContactIDBeforeDispatch(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Подбери окно для учебной встречи, событие не создавай", false)
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_calendar_reference", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": "https://calendar.example.test/ews", "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		q.workflowSeed()
		definition := q.workflowDefinition("builtin.chat")
		personID := "00000000-0000-4000-8000-000000000001"
		observations := []M{{"tool_id": "core.address_book.search", "status": "COMPLETED", "result": M{"items": []M{{"person_id": personID, "email": "participant@example.test"}}, "preferred_person_id": personID}}}
		env := workflowEventEnvelope(M{})
		env["original"] = original
		frame, problem := q.chatStartTool(M{"tool_id": "core.calendar.common_slots", "arguments": M{"availability_id": personID, "duration_minutes": 30, "statuses": []string{"free"}}}, env, M{"id": newID()}, M{"definition_id": definition["id"], "mode": "live", "object_id": original["id"]}, observations, "synthetic_bad_availability", original, true)
		if frame != nil || !strings.Contains(problem, "core.calendar.availability") || !strings.Contains(problem, "availability_id") {
			t.Fatal("contact UUID was dispatched as an availability snapshot instead of actionable rejection", frame, problem)
		}
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='tool'`, original["id"]), "n") != 0 {
			t.Fatal("invalid reference created a calendar tool run")
		}
	})
}

func TestChatCalendarReferencesRequireFreshSnapshots(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		fresh, explicit, expired, missing, contact := newID(), newID(), newID(), newID(), newID()
		for _, id := range []string{fresh, explicit, expired} {
			q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,'{}')`, "calendar-availability:"+id)
		}
		q.wfExec(`UPDATE wf_sessions SET updated_at=now()-interval '3 days' WHERE id=$1`, "calendar-availability:"+expired)
		observations := []M{
			{"tool_id": "core.address_book.search", "status": "COMPLETED", "result": M{"person_id": contact}},
			{"tool_id": "core.calendar.availability", "status": "FAILED", "result": M{"availability_id": missing}},
			{"tool_id": "core.calendar.availability", "status": "COMPLETED", "result": M{"availability_id": expired}},
			{"tool_id": "core.calendar.availability", "status": "COMPLETED", "result": M{"availability_id": fresh}},
		}
		ids := q.chatCalendarAvailabilityIDs(M{"query": "Сохранённая проверка " + explicit + "; контакт " + contact}, observations)
		if !slices.Equal(ids, []string{fresh, explicit}) {
			t.Fatal("non-provider, missing or expired ID reached calendar schema", ids)
		}
		for _, id := range []string{contact, expired, missing} {
			if q.chatCalendarReferenceProblem("core.calendar.common_slots", M{"availability_id": id}) == "" {
				t.Fatal("invalid snapshot passed pre-dispatch validation", id)
			}
		}
		if problem := q.chatCalendarReferenceProblem("core.calendar.common_slots", M{"availability_id": fresh}); problem != "" {
			t.Fatal("fresh snapshot rejected", problem)
		}
	})
}

func TestChatCalendarToolSchemaExposesPrerequisite(t *testing.T) {
	catalog := calendarToolComponents()
	for _, tool := range catalog {
		tool["input_schema"] = tool["parameters_schema"]
	}
	consumer := chatCatalogTool(catalog, "core.calendar.common_slots")
	before := hash(consumer)
	available := chatCalendarReferenceTools(catalog, []M{consumer}, nil)
	if chatCatalogTool(available, "core.calendar.common_slots") != nil || chatCatalogTool(available, "core.calendar.availability") == nil || chatCatalogTool(available, "core.calendar.find_time") == nil {
		t.Fatal("snapshot consumer offered without its provider", available)
	}
	id := newID()
	available = chatCalendarReferenceTools(catalog, []M{consumer}, []string{id})
	schema := obj(chatCatalogTool(available, "core.calendar.common_slots"), "input_schema")
	args := M{"availability_id": id, "duration_minutes": 30, "statuses": []string{"free"}}
	if problem := workflowSchemaProblem(schema, args); problem != "" {
		t.Fatal("real provider ID rejected by schema", problem)
	}
	args["availability_id"] = newID()
	if workflowSchemaProblem(schema, args) == "" || hash(consumer) != before {
		t.Fatal("invented UUID accepted or shared catalog mutated")
	}
}
