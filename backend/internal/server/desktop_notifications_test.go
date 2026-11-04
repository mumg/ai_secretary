package server

import "testing"

func TestDesktopNotificationDeliveryIsSeparateFromReadingAndVersioned(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Учебная задача"}, 201).(map[string]any))
	device := newID()
	base := "/api/v1/ui/desktop-notifications/" + device
	call(t, s, "POST", "/api/v1/ui/desktop-notifications/register", M{"device_id": device}, 200)
	snapshot := func() M { return M(call(t, s, "GET", base, nil, 200).(map[string]any)) }
	if len(workflowRecords(snapshot()["items"])) != 0 {
		t.Fatal("First installation replayed history")
	}
	policySQL(t, s, "UPDATE tasks SET description='Новые учебные сведения' WHERE id=$1", task["id"])
	rows := workflowRecords(snapshot()["items"])
	if len(rows) != 1 {
		t.Fatal("Task update was not queued", rows)
		return
	}
	first := rows[0]
	call(t, s, "POST", base+"/delivered", M{"items": rows}, 200)
	if len(workflowRecords(snapshot()["items"])) != 0 || num(obj(snapshot(), "new_counts"), "tasks") != 1 {
		t.Fatal("Delivery marked task read or was repeated")
	}
	policySQL(t, s, "UPDATE tasks SET status='COMPLETED' WHERE id=$1", task["id"])
	call(t, s, "POST", base+"/delivered", M{"items": []M{first}}, 200)
	current := workflowRecords(snapshot()["items"])
	if len(current) != 1 || current[0]["revision"] == first["revision"] {
		t.Fatal("Late delivery hid newer update", current)
		return
	}
	call(t, s, "PUT", "/api/v1/tasks/"+str(task, "id")+"/viewed", M{"notification_revision": first["revision"]}, 200)
	if num(obj(snapshot(), "new_counts"), "tasks") != 1 {
		t.Fatal("Late read hid newer completion")
	}
	call(t, s, "PUT", "/api/v1/tasks/"+str(task, "id")+"/viewed", M{"notification_revision": current[0]["revision"]}, 200)
	if num(obj(snapshot(), "new_counts"), "tasks") != 0 || len(workflowRecords(snapshot()["items"])) != 0 {
		t.Fatal("Viewed task remained unread")
	}
}
func TestMeetingResultUnreadCountsAndDesktopUpdates(t *testing.T) {
	s := testServer(t)
	device := newID()
	base := "/api/v1/ui/desktop-notifications/" + device
	call(t, s, "POST", "/api/v1/ui/desktop-notifications/register", M{"device_id": device}, 200)
	var result M
	policyJob(t, s, func(q *request) {
		source := q.insert("communication_sources", M{"id": "synthetic_results", "label": "Учебный источник", "source_type": "imap", "enabled": false})
		event := q.createEvent(M{"source_id": source["id"], "source_type": "imap", "external_id": "synthetic-native-result", "event_type": "meeting_transcript", "subject": "Учебная встреча", "body": "Учебная запись", "occurred_at": "2026-01-01T10:00:00Z", "content_hash": "synthetic-native"})
		result = q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": event["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Учебный итог", "starts_at": "2026-01-01T10:00:00Z", "ends_at": "2026-01-01T10:30:00Z", "summary": "Учебное решение"})
	})
	get := func() M { return M(call(t, s, "GET", base, nil, 200).(map[string]any)) }
	first := get()
	if num(obj(first, "new_counts"), "results") != 1 || len(workflowRecords(first["items"])) != 1 {
		t.Fatal("Result not counted", first)
	}
	call(t, s, "PUT", "/api/v1/meeting-results/"+str(result, "id")+"/viewed", M{"notification_revision": result["notification_revision"]}, 200)
	if num(obj(get(), "new_counts"), "results") != 0 {
		t.Fatal("Result read receipt ignored")
	}
	policySQL(t, s, "UPDATE meeting_results SET summary='Новое учебное решение' WHERE id=$1", result["id"])
	if num(obj(get(), "new_counts"), "results") != 1 {
		t.Fatal("Updated result not unread again")
	}
	policySQL(t, s, "DELETE FROM meeting_results WHERE id=$1", result["id"])
	if num(obj(get(), "new_counts"), "results") != 0 || len(workflowRecords(get()["items"])) != 0 {
		t.Fatal("Deleted result retained notification")
	}
}

func TestDesktopChatUpdatesHaveIndependentDeviceReceipts(t *testing.T) {
	s := testServer(t)
	first, second := newID(), newID()
	register := func(id string) {
		call(t, s, "POST", "/api/v1/ui/desktop-notifications/register", M{"device_id": id}, 200)
	}
	register(first)
	register(second)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"title": "Учебный разговор"}, 201).(map[string]any))
	request := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Учебный вопрос", "session_id": session["id"]}, 202).(map[string]any))
	pending := func(id string) []M {
		return workflowRecords(M(call(t, s, "GET", "/api/v1/ui/desktop-notifications/"+id, nil, 200).(map[string]any))["items"])
	}
	if len(pending(first)) != 0 {
		t.Fatal("Unfinished request notified")
	}
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer='Учебный ответ' WHERE id=$1", request["id"])
	rows := pending(first)
	if len(rows) != 1 || rows[0]["session_id"] != session["id"] {
		t.Fatal("Missing completed chat", rows)
	}
	register(first)
	if len(pending(first)) != 1 {
		t.Fatal("Reconnect silently consumed update")
	}
	call(t, s, "POST", "/api/v1/ui/desktop-notifications/"+first+"/delivered", M{"items": rows}, 200)
	if len(pending(first)) != 0 || len(pending(second)) != 1 {
		t.Fatal("Device receipts are not independent")
	}
	policySQL(t, s, "UPDATE chat_requests SET updated_at=now() WHERE id=$1", request["id"])
	if len(pending(first)) != 0 {
		t.Fatal("Technical update duplicated answer")
	}
	call(t, s, "PUT", "/api/v1/chat/requests/"+str(request, "id")+"/viewed", M{"result_revision": 1}, 200)
	if len(pending(second)) != 0 {
		t.Fatal("Read answer still queued")
	}
}
