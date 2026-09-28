package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMeetingSummaryMailIsSavedInSentAndSkippedOnImport(t *testing.T) {
	var requestBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := make([]byte, 65536)
		n, _ := r.Body.Read(data)
		requestBody = string(data[:n])
		w.Header().Set("Content-Type", "text/xml")
		w.Write([]byte(`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><m:CreateItemResponse xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages"><m:ResponseMessages><m:CreateItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode></m:CreateItemResponseMessage></m:ResponseMessages></m:CreateItemResponse></s:Body></s:Envelope>`))
	}))
	defer upstream.Close()
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"meeting_results": M{"auto_send": true, "signature": "Best regards"}}}, 200)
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
	if !strings.Contains(requestBody, `MessageDisposition="SendAndSaveCopy"`) || !strings.Contains(requestBody, `Id="sentitems"`) || !strings.Contains(requestBody, "Best regards") || !strings.Contains(requestBody, "guest@example.test") || strings.Contains(requestBody, `<t:EmailAddress>owner@example.test</t:EmailAddress></t:Mailbox></t:ToRecipients>`) {
		t.Fatalf("unexpected EWS request: %s", requestBody)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		mailing := q.one("SELECT * FROM meeting_result_mailings WHERE id=$1", mailID)
		source := q.get("communication_sources", "mail")
		parsed := parsedMail{Event: M{"external_id": "sent", "event_type": "email", "subject": mailing["subject"], "body": mailing["body"], "author": "owner@example.test", "occurred_at": time.Now().UTC(), "thread_external_id": "sent-thread", "raw_headers": M{"X-AI-Secretary-Mail-ID": mailID}}}
		if !q.persistMail(source, "OUTGOING", parsed) {
			t.Error("sent copy not saved")
		}
		event := q.one("SELECT * FROM communication_events WHERE source_id='mail' AND external_id='sent'")
		if event["analysis_state"] != "SKIPPED" || !boolean(obj(event, "analysis_result"), "generated_meeting_summary") {
			t.Errorf("sent copy entered analysis: %v", event)
		}
		result := q.get("meeting_results", resultID)
		q.resultMailState(result)
		if result["send_status"] != "SENT" {
			t.Errorf("send status not recorded: %v", result)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMeetingSummaryAutoSendRequiresOrganizerAndDoesNotResendAfterEdit(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"meeting_results": M{"auto_send": true, "signature": "Signed"}}}, 200)
	var resultID string
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": true, "settings": M{"primary_smtp_address": "owner@example.test"}})
		start := time.Now().UTC().Add(-time.Hour)
		invitation := q.insert("communication_events", M{"source_id": source["id"], "source_type": "exchange", "external_id": "invite", "event_type": "meeting_invitation", "body": "Review", "occurred_at": start, "content_hash": "invite"})
		meeting := q.insert("meetings", M{"source_id": source["id"], "source_event_id": invitation["id"], "external_uid": "one", "last_event_at": start, "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "organizer": M{"address": "owner@example.test"}, "attendees": []M{{"address": "owner@example.test"}, {"address": "guest@example.test"}}})
		transcript := q.insert("communication_events", M{"source_id": source["id"], "source_type": "mts_link", "external_id": "transcript", "event_type": "meeting_transcript", "body": "Review", "occurred_at": time.Now().UTC(), "content_hash": "transcript"})
		result := q.insert("meeting_results", M{"source_id": source["id"], "source_event_id": transcript["id"], "calendar_meeting_id": meeting["id"], "origin_type": "mts_transcript", "transcript_status": "ready", "title": "Project review", "starts_at": start, "ends_at": start.Add(30 * time.Minute), "summary": "Agreed on rollout", "auto_send_eligible": true})
		resultID = str(result, "id")
		if mailing := q.queueMeetingMail(result, true); mailing == nil || mailing["status"] != "PENDING" || !strings.Contains(str(mailing, "body"), "Signed") {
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
