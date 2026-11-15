package server

import "testing"

func TestChatDeleteSessionWithArtifactRevisionsAndPreviews(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Создай учебный файл", false)
	other := chatContextFixture(t, s, "", "Другой учебный разговор", false)
	var doc, image, otherDoc M
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		contextID := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", contextID, turn["session_id"], "Учебный макет", workflowJSON(M{"text": "Учебный текст"}))
		doc = q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(contextID, str(turn, "session_id"), false), nil, nil, nil)
		image = q.saveToolFileMedia(M{}, M{"filename": "preview.png"}, previewPNG("neutral"), nil, true, "image/png")
		q.artifactEvent(turn, "fixture.saved", M{"artifact": doc["id"]})
		otherContext := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", otherContext, other["session_id"], "Другой макет", workflowJSON(M{"text": "Другой учебный текст"}))
		otherDoc = q.artifactPublish(other, "", 0, "Другой макет", "application/json", nil, q.chatContextRecord(otherContext, str(other, "session_id"), false), nil, nil, nil)
	})
	run := previewRun(t, s, turn, "core.files.preview", M{"file_id": image["id"], "title": "Учебный предпросмотр"})
	artifactTestJob(t, s, func(q *request) {
		preview := q.one("SELECT id FROM chat_previews WHERE request_id=$1", turn["id"])
		q.exec("INSERT INTO chat_artifact_previews(preview_id,artifact_id,revision) VALUES($1,$2,$3)", preview["id"], doc["id"], doc["revision"])
		if q.one("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "COMPLETED" {
			t.Fatal("fixture preview did not complete")
		}
	})
	if sessions := workflowRecords(call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true", nil, 200)); len(sessions) != 2 {
		t.Fatal("existing chats are missing from the selector API", len(sessions))
	}
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(turn, "session_id"), nil, 204)
	call(t, s, "GET", "/api/v1/chat/requests/"+str(other, "id"), nil, 200)
	if sessions := workflowRecords(call(t, s, "GET", "/api/v1/chat/sessions?include_objects=true", nil, 200)); len(sessions) != 1 || sessions[0]["id"] != other["session_id"] {
		t.Fatal("deletion hid a different conversation", sessions)
	}
	artifactTestJob(t, s, func(q *request) {
		if q.artifactRevision(other, str(otherDoc, "id"), 0, false)["id"] != otherDoc["id"] {
			t.Fatal("deletion affected another conversation's artifact")
		}
		for _, table := range []string{"chat_requests", "chat_artifacts", "chat_artifact_events", "chat_previews", "chat_context_items"} {
			if num(q.one("SELECT count(*) AS n FROM "+table+" WHERE session_id=$1", turn["session_id"]), "n") != 0 {
				t.Fatal("deleted conversation retained private rows", table)
			}
		}
	})
}
