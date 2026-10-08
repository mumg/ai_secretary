package server

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func runExchangeResumeCase(t *testing.T) {
	t.Helper()
	var firstBatch, lastBatch int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(body, "<m:FindItem "):
			items := ""
			if strings.Contains(body, `Id="inbox"`) {
				for index := 1; index <= 21; index++ {
					items += fmt.Sprintf(`<t:Message><t:ItemId Id="mail-%02d"/></t:Message>`, index)
				}
			}
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items>%s</t:Items></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`, items)
		case strings.Contains(body, "<m:GetItem>"):
			if strings.Contains(body, `Id="mail-01"`) {
				firstBatch++
			} else {
				lastBatch++
				if lastBatch == 1 {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
			}
			items := ""
			for index := 1; index <= 21; index++ {
				id := fmt.Sprintf("mail-%02d", index)
				if !strings.Contains(body, `Id="`+id+`"`) {
					continue
				}
				mail := fmt.Sprintf("From: Sender <sender@example.test>\r\nTo: Owner <owner@example.test>\r\nDate: Thu, 08 Oct 2026 12:00:00 +0000\r\nSubject: Sample update %02d\r\nMessage-ID: <%s@example.test>\r\n\r\nNeutral sample body", index, id)
				items += fmt.Sprintf(`<t:Message><t:ItemId Id="%s"/><t:DateTimeReceived>2026-10-08T12:00:00Z</t:DateTimeReceived><t:MimeContent>%s</t:MimeContent></t:Message>`, id, base64.StdEncoding.EncodeToString([]byte(mail)))
			}
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:Items>%s</m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`, items)
		default:
			t.Errorf("unexpected EWS operation")
		}
	}))
	defer upstream.Close()
	s := testServer(t)
	if _, err := s.job(context.Background(), func(q *request) bool {
		q.insert("communication_sources", M{"id": "exchange_resume", "label": "Sample Exchange",
			"source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth",
				"primary_smtp_address": "owner@example.test"}})
		return true
	}); err != nil {
		t.Fatal(err)
	}
	run := func() error {
		_, err := s.job(context.Background(), func(q *request) bool {
			q.exchangeSync(q.get("communication_sources", "exchange_resume"), false)
			return true
		})
		return err
	}
	if err := run(); err == nil {
		t.Fatal("interrupted second batch did not fail")
	}
	var imported int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE source_id='exchange_resume' AND event_type='email'").Scan(&imported); err != nil || imported != 20 {
		t.Fatalf("first batch was not committed: %d %v", imported, err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE source_id='exchange_resume' AND event_type='email'").Scan(&imported); err != nil || imported != 21 {
		t.Fatalf("resume lost or duplicated mail: %d %v", imported, err)
	}
	if firstBatch != 1 || lastBatch != 2 {
		t.Fatalf("already committed mail was downloaded again: first=%d last=%d", firstBatch, lastBatch)
	}
	var cursor string
	if err := s.Pool.QueryRow(context.Background(), "SELECT cursor_value FROM source_cursors WHERE source_id='exchange_resume' AND cursor_key='exchange_progress:inbox'").Scan(&cursor); err != nil || cursor != "" {
		t.Fatalf("completed import left a checkpoint: %q %v", cursor, err)
	}
}

func TestExchangeImportResumesAfterInterruptedBatch(t *testing.T) {
	runExchangeResumeCase(t)
}
