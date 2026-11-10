package server

import (
	"strings"
	"testing"
)

func TestChatExecutionTimelineUsesAcceptedInputVersion(t *testing.T) {
	id := newID()
	request := M{"id": id, "created_at": "2026-01-01T10:00:00Z", "user_updates": []M{}}
	child := M{"object_id": id, "created_at": "2026-01-01T10:01:00Z", "updated_at": "2026-01-01T10:04:00Z", "input": M{"context": M{"_ai_updates_revision": hash(request["user_updates"])}}}
	observation := M{"status": "COMPLETED", "execution": chatExecutionEvent(child), "saved_state": M{"id": newID(), "revision": 2, "path": "/items/0"}}
	input := M{"observations": []M{observation}}
	before := hash(input)
	project := workflowClone(input)
	chatModelExecutionTimeline(project, request)
	event := obj(workflowRecords(project["observations"])[0], "execution")
	if event["input_relation"] != "result_of_current_input" || event["started_at"] != child["created_at"] || event["finished_at"] != child["updated_at"] {
		t.Fatal("Confirmed action lost its causal input version", event)
	}
	if saved := obj(workflowRecords(project["observations"])[0], "saved_state"); saved["new_user_feedback_since_change"] != false || saved["input_relation"] != "result_of_current_input" {
		t.Fatal("The applied state lost its feedback chronology", saved)
	}
	// The action finishes after the update, but accepted the earlier input.
	request["user_updates"] = []M{{"text": "Теперь используй другой вариант", "at": "2026-01-01T10:02:00Z"}}
	project = workflowClone(input)
	chatModelExecutionTimeline(project, request)
	if obj(workflowRecords(project["observations"])[0], "execution")["input_relation"] != "before_latest_user_update" || obj(project, "execution_timeline")["latest_user_update_at"] != "2026-01-01T10:02:00Z" {
		t.Fatal("Late completion was promoted to a newer user instruction", project)
	}
	child["input"] = M{"context": M{"_ai_updates_revision": hash(request["user_updates"])}}
	project = M{"observations": []M{{"execution": chatExecutionEvent(child)}}}
	chatModelExecutionTimeline(project, request)
	if obj(workflowRecords(project["observations"])[0], "execution")["input_relation"] != "result_of_current_input" || hash(input) != before {
		t.Fatal("New input version was lost or the durable observation changed")
	}
	for _, sample := range []struct {
		event M
		want  string
	}{
		{M{"request_id": newID(), "user_updates_revision": hash(request["user_updates"])}, "other_request"},
		{M{"request_id": id, "finished_at": "2026-01-01T11:00:00Z"}, "timing_unknown"},
	} {
		project := M{"observations": []M{{"execution": sample.event}}}
		chatModelExecutionTimeline(project, request)
		if obj(workflowRecords(project["observations"])[0], "execution")["input_relation"] != sample.want {
			t.Fatal("Missing or foreign provenance became current", project)
		}
	}
}

func TestChatWorkflowCarriesExecutionInputProvenance(t *testing.T) {
	s := testServer(t)
	verified := false
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.chat_context.save", "arguments": M{"title": "Учебная запись", "value": M{"text": "Согласованный вариант"}}}
		}
		event := obj(observations[0], "execution")
		timeline := obj(input, "execution_timeline")
		if event["request_id"] != timeline["request_id"] || !strings.HasPrefix(str(event, "request_id"), "ref_") || event["input_relation"] != "result_of_current_input" || event["started_at"] == nil || event["finished_at"] == nil || event["user_updates_revision"] != timeline["current_input_revision"] {
			t.Error("The wire input lost the real action's provenance", event, timeline)
		}
		verified = true
		return M{"action": "answer", "answer": "Рабочая запись сохранена."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Сохрани рабочую запись: согласованный вариант"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 25)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !verified {
		t.Fatal("The actual workflow did not deliver the causal result", row["status"], row["error"])
	}
}
