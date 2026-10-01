package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMeetingSummaryMailEmbedsSignatureImage(t *testing.T) {
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg=="
	requests := []string{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		request := string(data)
		requests = append(requests, request)
		response := `<m:SendItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode></m:SendItemResponseMessage>`
		if strings.Contains(request, "<m:CreateItem ") {
			response = `<m:CreateItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="draft-1" ChangeKey="key-1"/></t:Message></m:Items></m:CreateItemResponseMessage>`
		} else if strings.Contains(request, "<m:CreateAttachment>") {
			response = `<m:CreateAttachmentResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Attachments><t:FileAttachment><t:AttachmentId Id="attachment-1" RootItemChangeKey="key-2"/></t:FileAttachment></m:Attachments></m:CreateAttachmentResponseMessage>`
		}
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages" xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"><s:Body>` + response + `</s:Body></s:Envelope>`))
	}))
	defer upstream.Close()
	s := testServer(t)
	image := M{"id": "logo1", "name": "logo.png", "content_type": "image/png", "data": png}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"mail_signature": M{"text": "Regards\n[[image:logo1]]", "images": []any{image}}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		start := time.Now().UTC().Add(-time.Hour)
		invitation := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": "invite", "event_type": "meeting_invitation", "body": "Review", "occurred_at": start, "content_hash": "invite"})
		meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": invitation["id"], "external_uid": "one", "last_event_at": start, "title": "Review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "owner@example.test"}, "attendees": []M{{"address": "guest@example.test"}}})
		transcript := q.insert("communication_events", M{"source_id": source["id"], "source_type": "mts_link", "external_id": "transcript", "event_type": "meeting_transcript", "body": "Review", "occurred_at": start, "content_hash": "transcript"})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": transcript["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Agreed"})
		mailing := q.queueMeetingMail(result, false)
		if boolean(mailing, "draft_only") {
			t.Error("manual send was queued as a draft")
		}
		if len(meetingAttendees(mailing["inline_images"])) != 1 {
			t.Errorf("image was not saved with queued mail: %v", mailing)
		}
		if !strings.Contains(str(mailing, "subject"), "Review") || strings.Contains(str(mailing, "body"), "Review") {
			t.Error("meeting title must appear in the subject, not the body")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	// A later automation change must not alter a queued manual send.
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"meeting_results": M{"automation": "draft"}}}, 200)
	if !s.dispatchMeetingMail(context.Background()) {
		t.Fatal("queued mail not dispatched")
	}
	if len(requests) != 3 || !strings.Contains(requests[0], `MessageDisposition="SaveOnly"`) || !strings.Contains(requests[0], `BodyType="HTML"`) || !strings.Contains(requests[0], "cid:signature-logo1@ai-secretary") || !strings.Contains(requests[1], `<t:IsInline>true</t:IsInline>`) || !strings.Contains(requests[1], png) || !strings.Contains(requests[2], "<m:SendItem ") {
		t.Fatalf("unexpected Exchange image delivery sequence: %v", requests)
	}
	attachment, err := parseXML([]byte(requests[1]))
	if err != nil {
		t.Fatal(err)
	}
	parent := attachment.first("ParentItemId")
	if parent.Attr["Id"] != "draft-1" || parent.Attr["ChangeKey"] != "key-1" || len(parent.Children) != 0 {
		t.Fatalf("invalid EWS attachment parent item: %+v", parent)
	}
	policyJob(t, s, func(q *request) {
		mailing := q.one("SELECT * FROM meeting_result_mailings ORDER BY requested_at DESC LIMIT 1")
		if mailing["status"] != "SENT" || mailing["sent_at"] == nil {
			t.Fatalf("manual send was not sent: %v", mailing["status"])
		}
	})
}

func TestMeetingMailMarkdownRendersSafeHTML(t *testing.T) {
	body := "# Обзор\n\n## Резюме\n\n**Важный вывод** и [документ](https://example.test/doc).\n\n- Первый пункт\n- Второй пункт\n\n<script>alert(1)</script>"
	html := meetingMailHTML(body, nil)
	for _, expected := range []string{"<h1>Обзор</h1>", "<h2>Резюме</h2>", "<strong>Важный вывод</strong>", `<a href="https://example.test/doc">документ</a>`, "<li>Первый пункт</li>"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("Markdown not rendered: %s", expected)
		}
	}
	if strings.Contains(html, "<script>") {
		t.Fatal("raw HTML from a meeting result reached the email")
	}
}

func TestPreviouslySavedMeetingSignatureBecomesSharedMailSignature(t *testing.T) {
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		q.insert("system_settings", M{"id": 1, "payload": M{"meeting_results": M{"signature": "Earlier signature", "auto_send": false}}})
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	settings := call(t, s, "GET", "/api/v1/admin/settings", nil, 200).(map[string]any)["settings"].(map[string]any)
	if str(obj(M(settings), "mail_signature"), "text") != "Earlier signature" {
		t.Fatalf("old signature was not migrated: %v", settings["mail_signature"])
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"mail_signature": M{"text": "Shared signature"}}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		stored := obj(q.one("SELECT payload FROM system_settings WHERE id=1"), "payload")
		if str(obj(stored, "mail_signature"), "text") != "Shared signature" {
			t.Errorf("shared signature was not stored: %v", stored["mail_signature"])
		}
		if _, old := obj(stored, "meeting_results")["signature"]; old {
			t.Error("legacy signature remains in meeting settings")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMeetingSummaryManualMailSendsRegardlessOfAutomation(t *testing.T) {
	var requestBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := make([]byte, 65536)
		n, _ := r.Body.Read(data)
		requestBody = string(data[:n])
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><m:CreateItemResponse xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages" xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"><m:ResponseMessages><m:CreateItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="draft-1" ChangeKey="key-1"/></t:Message></m:Items></m:CreateItemResponseMessage></m:ResponseMessages></m:CreateItemResponse></s:Body></s:Envelope>`))
	}))
	defer upstream.Close()
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"meeting_results": M{"automation": "send"}, "mail_signature": M{"text": "Best regards"}}}, 200)
	var resultID, mailID string
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		start := time.Now().UTC().Add(-time.Hour)
		invitation := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": "invite", "event_type": "meeting_invitation", "body": "Review", "occurred_at": start, "content_hash": "invite"})
		meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": invitation["id"], "external_uid": "one", "last_event_at": start, "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "other@example.test"}, "attendees": []M{{"address": "owner@example.test"}, {"address": "guest@example.test"}}})
		transcript := q.insert("communication_events", M{"source_id": source["id"], "source_type": "mts_link", "external_id": "transcript", "event_type": "meeting_transcript", "body": "Review", "occurred_at": time.Now().UTC().Add(time.Second), "content_hash": "transcript"})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": transcript["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Agreed on rollout", "decisions": []string{"Start pilot"}, "agreements": []string{"Review next week"}, "auto_send_eligible": true})
		resultID = str(result, "id")
		if q.queueMeetingMail(result, true) != nil {
			t.Error("non-organizer queued an automatic email")
		}
		q.resultMailState(result)
		if boolean(result, "is_organizer") || boolean(result, "needs_summary_send") {
			t.Errorf("participant result incorrectly requires sending: %v", result)
		}
		context := q.meetingContext(str(meeting, "id"), false)
		if boolean(context, "needs_summary_send") || !boolean(context, "meeting_result_has_summary") || context["meeting_result_send_status"] != "NOT_SENT" {
			t.Errorf("participant's meeting must allow optional sending without warning: %v", context)
		}
		mailing := q.queueMeetingMail(result, false)
		mailID = str(mailing, "id")
		if again := q.queueMeetingMail(result, false); again["id"] != mailing["id"] {
			t.Error("duplicate mailing")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if !s.dispatchMeetingMail(context.Background()) {
		t.Fatal("queued mail not dispatched")
	}
	if !strings.Contains(requestBody, `MessageDisposition="SendAndSaveCopy"`) || !strings.Contains(requestBody, `Id="sentitems"`) || !strings.Contains(requestBody, `BodyType="HTML"`) || !strings.Contains(requestBody, "Best regards") || !strings.Contains(requestBody, "guest@example.test") || strings.Contains(requestBody, `<t:EmailAddress>owner@example.test</t:EmailAddress></t:Mailbox></t:ToRecipients>`) {
		t.Fatalf("unexpected EWS request: %s", requestBody)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		mailing := q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", mailID)
		source := q.get("communication_sources", "mail")
		parsed := parsedMail{Event: M{"external_id": "sent", "event_type": "email", "subject": mailing["subject"], "body": mailing["body"], "author": "owner@example.test", "occurred_at": time.Now().UTC(), "thread_external_id": "sent-thread", "raw_headers": M{"X-AI-Secretary-Mail-ID": mailID}}}
		if !q.persistMail(source, "OUTGOING", parsed) {
			t.Error("own mail copy not saved")
		}
		event := q.one("SELECT * FROM communication_events WHERE source_id='mail' AND external_id='sent'")
		if event["analysis_state"] != "SKIPPED" || !boolean(obj(event, "analysis_result"), "generated_meeting_summary") {
			t.Errorf("own mail copy entered analysis: %v", event)
		}
		result := q.get("meeting_results", resultID)
		q.resultMailState(result)
		if result["send_status"] != "SENT" || mailing["sent_at"] == nil {
			t.Errorf("sent status not recorded: %v", result)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMeetingSummaryAutoSendRequiresOrganizerAndDoesNotResendAfterEdit(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"meeting_results": M{"automation": "draft"}, "mail_signature": M{"text": "Signed"}}}, 200)
	var resultID string
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": true, "settings": M{"primary_smtp_address": "owner@example.test"}})
		start := time.Now().UTC().Add(-time.Hour)
		invitation := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": "invite", "event_type": "meeting_invitation", "body": "Review", "occurred_at": start, "content_hash": "invite"})
		meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": invitation["id"], "external_uid": "one", "last_event_at": start, "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "owner@example.test"}, "attendees": []M{{"address": "owner@example.test"}, {"address": "guest@example.test"}}})
		transcript := q.insert("communication_events", M{"source_id": source["id"], "source_type": "mts_link", "external_id": "transcript", "event_type": "meeting_transcript", "body": "Review", "occurred_at": time.Now().UTC(), "content_hash": "transcript"})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": transcript["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Agreed on rollout", "auto_send_eligible": true})
		resultID = str(result, "id")
		if mailing := q.queueMeetingMail(result, true); mailing == nil || mailing["status"] != "PENDING" || !boolean(mailing, "draft_only") || !strings.Contains(str(mailing, "body"), "Signed") {
			t.Errorf("organizer's summary not queued with signature: %v", mailing)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "PATCH", "/api/v1/meeting-results/"+resultID, M{"summary": "Updated summary", "decisions": []string{}, "agreements": []string{}}, 200)
	_, err = s.job(context.Background(), func(q *request) bool {
		result := q.get("meeting_results", resultID)
		if result["edited_at"] == nil || num(result, "edit_revision") != 1 {
			t.Errorf("edit timestamp or revision missing: %v", result)
		}
		if mailing := q.one("SELECT * FROM meeting_result_mailings WHERE result_id=$1", resultID); mailing["status"] != "CANCELLED" {
			t.Errorf("old queued mail was not cancelled: %v", mailing)
		}
		if q.queueMeetingMail(result, true) != nil {
			t.Error("editing a result queued another automatic email")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}
