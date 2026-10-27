package server

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func syntheticFollowupMeeting() (M, M, []M) {
	context := M{"type": "result", "id": newID(), "data": M{
		"title": "Обсуждение проекта А", "summary": "Результаты: согласован пилот проекта А. Предложено расширение; решение о расширении не принято. Открытый вопрос: сроки проверки.",
		"decisions": []string{"Провести пилот"}, "agreements": []string{"Вернуться к срокам проверки"},
		"meeting_url": "https://conference.example.test/room/existing",
		"meeting":     M{"title": "Обсуждение проекта А", "attendees": []M{{"name": "Ирина Учебная", "address": "owner@example.test"}, {"name": "Денис Примерный", "address": "guest@example.test"}}, "organizer": M{"address": "owner@example.test"}, "location": "https://conference.example.test/room/existing"},
		"source":      M{"id": newID(), "subject": "Обсуждение проекта А", "body": strings.Repeat("Исходная реплика обсуждения проекта А.\n", 700)},
	}}
	args := M{"subject": "Обсуждение проекта А — продолжение", "attendees": []string{"owner@example.test", "guest@example.test"}, "start": "2026-11-05T15:30:00+03:00", "end": "2026-11-05T16:00:00+03:00", "location": "https://conference.example.test/room/existing", "send_invitations": false,
		"body": "## Результаты предыдущей встречи\n\n- Согласован пилот проекта А.\n- Расширение предложено, решение не принято.\n\n## Вопросы следующей встречи\n\n1. Согласовать сроки проверки пилота.\n2. Обсудить условия расширения."}
	observations := []M{{"tool_id": "core.calendar.event_create", "run_id": newID(), "status": "COMPLETED", "arguments": args, "result": M{"status": "draft", "calendar_saved": true, "draft_only": true, "invitations_sent": false, "event_id": "synthetic-calendar-item", "start": args["start"], "end": args["end"]}}}
	return M{"query": "Назначь продолжение встречи и добавь результаты в повестку", "object_context": context, "user_identity": M{"addresses": []string{"owner@example.test"}}, "history": []M{}}, args, observations
}

func TestChatFollowupReviewContextsRetainGroundingWithoutTranscript(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"automation": M{"outgoing_mail_to_drafts": true}}}, 200)
	original, args, observations := syntheticFollowupMeeting()
	var stages atomic.Int32
	inspect := func(input M) {
		stages.Add(1)
		data := obj(obj(input, "object_context"), "data")
		if str(obj(data, "source"), "body") != "" || !boolean(data, "source_body_omitted") || data["source_body_tool"] != "core.context.refresh" {
			t.Error("a reviewer received the repeated source transcript or lost the retrieval path")
		}
		for _, fact := range []string{"guest@example.test", "https://conference.example.test/room/existing", "решение о расширении не принято"} {
			if !strings.Contains(string(workflowJSON(data)), fact) {
				t.Error("reviewer lost grounded fact", fact)
			}
		}
		if !boolean(obj(input, "automation_rules"), "outgoing_mail_to_drafts") || input["timezone"] != "Europe/Moscow" {
			t.Error("reviewer lost effective delivery rules or timezone")
		}
	}
	chatWorkflowModel(t, s, func(M) any { t.Error("unexpected planner call"); return M{} }, func(input M) any {
		inspect(input)
		return M{"allowed": true, "require_review": false, "reason": "Разрешено сохранить событие без отправки"}
	}, func(input M) any {
		inspect(input)
		return M{"faithful": true, "issues": []string{}}
	}, func(input M) any {
		inspect(input)
		return M{"valid": true, "issues": []string{}}
	})
	policyJob(t, s, func(q *request) {
		before := string(workflowJSON(original))
		input := q.chatTimeInput(M{"observations": []M{
			{"tool_id": "core.review", "status": "COMPLETED", "arguments": M{"title": "Подтвердить время"}, "result": M{"status": "APPROVED"}},
			{"tool_id": "core.people.request", "status": "COMPLETED", "result": M{"status": "APPROVED"}},
			{"tool_id": "core.review", "status": "invalid_call", "result": M{"status": "APPROVED"}},
		}})
		if decisions := workflowRecords(input["user_decisions"]); len(decisions) != 1 || obj(decisions[0], "question")["title"] != "Подтвердить время" || obj(decisions[0], "answer")["status"] != "APPROVED" {
			t.Error("confirmed user decisions were lost or mixed with third-party data")
		}
		compact := q.chatModelObjectContext(original["object_context"])
		fullSize, compactSize := len(workflowJSON(original["object_context"])), len(workflowJSON(compact))
		if compactSize*5 >= fullSize {
			t.Error("synthetic transcript was not meaningfully compacted", fullSize, compactSize)
		}
		t.Logf("model object context bytes: %d -> %d", fullSize, compactSize)
		understanding := M{"goal": original["query"], "completion_criteria": []string{"Сохранено продолжение встречи с результатами и существующей ссылкой"}, "scope": []string{"Без отправки приглашений"}}
		q.chatGoalReview(original, M{}, understanding, nil)
		q.chatToolPolicy(original, M{}, M{"id": "core.calendar.event_create"}, args, nil)
		q.chatCompletionReview(original, M{}, M{"understanding": understanding}, M{"answer": "Встреча сохранена в календаре, приглашения не отправлены.", "completion": M{"status": "achieved", "basis": "Сохранён календарный черновик"}}, observations, nil)
		if string(workflowJSON(original)) != before {
			t.Error("model context projection mutated execution evidence")
		}
		withoutSummary := workflowClone(obj(original, "object_context"))
		delete(obj(withoutSummary, "data"), "summary")
		if str(obj(obj(q.chatModelObjectContext(withoutSummary), "data"), "source"), "body") == "" {
			t.Error("unsummarized source was silently removed")
		}
	})
	if stages.Load() != 3 {
		t.Fatal("goal, policy and completion reviewers were not all checked", stages.Load())
	}
}

func TestChatCompactMeetingSourceRemainsReadableOnDemand(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "synthetic_meeting", "label": "Synthetic meeting", "source_type": "mts_link", "enabled": true})
		text := strings.Repeat("Исходная реплика.\n", 500) + "Последняя проверяемая реплика."
		event := q.createEvent(M{"source_id": source["id"], "source_type": "mts_link", "external_id": "synthetic-transcript", "event_type": "meeting_transcript", "body": text, "occurred_at": time.Now().UTC(), "content_hash": "synthetic-transcript"})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": event["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Обсуждение проекта А", "summary": "Резюме обсуждения", "starts_at": time.Now().UTC().Add(-time.Hour), "ends_at": time.Now().UTC()})
		original := q.chatObject("result", str(result, "id"))
		compact := q.chatModelObjectContext(original)
		env := M{"original": M{"object_context": compact}, "context": M{}}
		state, _ := q.workflowExecutionTool(workflowNode{Type: "core.context.refresh", Parameters: M{}}, env, M{}, M{})
		read := obj(obj(env, "context"), "tool_result")
		if state != "COMPLETED" || str(obj(obj(read, "data"), "source"), "body") != text {
			t.Error("explicit source read lost the original transcript")
		}
		found := false
		for _, tool := range chatAvailableTools(q.toolCatalog(), nil) {
			found = found || tool["id"] == "core.context.refresh"
		}
		if !found {
			t.Error("compact context does not have an immediately available source reader")
		}
	})
}
