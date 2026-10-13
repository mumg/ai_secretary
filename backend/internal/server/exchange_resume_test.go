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

func writeExchangeTestFolders(w http.ResponseWriter) {
	fmt.Fprint(w, `<s:Envelope><s:Body><m:GetFolderResponse><m:ResponseMessages>`)
	for _, id := range []string{"inbox-id", "sent-id", "deleted-id", "drafts-id", "outbox-id"} {
		fmt.Fprintf(w, `<m:GetFolderResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Folders><t:Folder><t:FolderId Id="%s"/></t:Folder></m:Folders></m:GetFolderResponseMessage>`, id)
	}
	fmt.Fprint(w, `</m:ResponseMessages></m:GetFolderResponse></s:Body></s:Envelope>`)
}

func writeExchangeTestFolderHierarchy(w http.ResponseWriter, folders string) {
	fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindFolderResponse><m:ResponseMessages><m:FindFolderResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Folders>%s</t:Folders></m:RootFolder></m:FindFolderResponseMessage></m:ResponseMessages></m:FindFolderResponse></s:Body></s:Envelope>`, folders)
}

func runExchangeResumeCase(t *testing.T) {
	t.Helper()
	var firstBatch, lastBatch int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(body, "<m:GetFolder>"):
			writeExchangeTestFolders(w)
		case strings.Contains(body, "<m:FindFolder "):
			writeExchangeTestFolderHierarchy(w, "")
		case strings.Contains(body, "<m:FindItem "):
			items := ""
			if strings.Contains(body, `Id="inbox"`) && strings.Contains(body, `FieldURI="item:DateTimeReceived"`) {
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

func TestExchangeGetItemRetriesTruncatedXML(t *testing.T) {
	getCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		if !strings.Contains(body, "<m:GetItem>") {
			t.Errorf("unexpected EWS operation")
			return
		}
		getCalls++
		w.Header().Set("Content-Type", "text/xml")
		if getCalls == 1 {
			fmt.Fprint(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages>`)
			return
		}
		fmt.Fprint(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`)
	}))
	defer upstream.Close()
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange_truncated", "label": "Sample Exchange", "source_type": "exchange", "enabled": true,
			"settings": M{"ews_url": upstream.URL, "auth_type": "noauth"}})
		if got := q.ews(source, `<m:GetItem><m:ItemIds/></m:GetItem>`).first("ResponseCode").Text; got != "NoError" {
			t.Errorf("unexpected response: %q", got)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if getCalls != 2 {
		t.Fatalf("expected one retry, got %d requests", getCalls)
	}
}

func TestExchangeGetItemParsesDiskCachedResponse(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<s:Envelope><s:Body><m:GetItemResponse>`)
		comment := "<!--" + strings.Repeat("x", 1<<20) + "-->"
		for range 65 {
			_, _ = io.WriteString(w, comment)
		}
		fmt.Fprint(w, `<m:ResponseCode>NoError</m:ResponseCode></m:GetItemResponse></s:Body></s:Envelope>`)
	}))
	defer upstream.Close()
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange_large_response", "label": "Sample Exchange", "source_type": "exchange", "enabled": true,
			"settings": M{"ews_url": upstream.URL, "auth_type": "noauth"}})
		if got := q.ews(source, `<m:GetItem><m:ItemIds/></m:GetItem>`).first("ResponseCode").Text; got != "NoError" {
			t.Errorf("disk-cached response was not parsed: %q", got)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestExchangeImportContinuesAfterMessageMovedOrDeleted(t *testing.T) {
	getCalls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(body, "<m:GetFolder>"):
			writeExchangeTestFolders(w)
		case strings.Contains(body, "<m:FindFolder "):
			folders := `<t:Folder><t:FolderId Id="inbox-id"/><t:ParentFolderId Id="root-id"/></t:Folder>` +
				`<t:Folder><t:FolderId Id="deleted-id"/><t:ParentFolderId Id="root-id"/></t:Folder>` +
				`<t:Folder><t:FolderId Id="rules-id"/><t:ParentFolderId Id="root-id"/></t:Folder>` +
				`<t:Folder><t:FolderId Id="nested-id"/><t:ParentFolderId Id="rules-id"/></t:Folder>` +
				`<t:Folder><t:FolderId Id="deleted-child-id"/><t:ParentFolderId Id="deleted-id"/></t:Folder>`
			writeExchangeTestFolderHierarchy(w, folders)
		case strings.Contains(body, "<m:FindItem "):
			items := ""
			if strings.Contains(body, `Id="inbox"`) && strings.Contains(body, `FieldURI="item:DateTimeReceived"`) {
				items = `<t:Message><t:ItemId Id="mail-gone"/></t:Message><t:Message><t:ItemId Id="mail-present"/></t:Message>`
			} else if strings.Contains(body, `Id="nested-id"`) {
				items = `<t:Message><t:ItemId Id="mail-moved"/></t:Message>`
			} else if strings.Contains(body, `Id="deleted-child-id"`) || strings.Contains(body, `Id="deleted-id"`) {
				t.Error("deleted-items folder was scanned")
			}
			fmt.Fprintf(w, `<s:Envelope><s:Body><m:FindItemResponse><m:ResponseMessages><m:FindItemResponseMessage><m:ResponseCode>NoError</m:ResponseCode><m:RootFolder IncludesLastItemInRange="true"><t:Items>%s</t:Items></m:RootFolder></m:FindItemResponseMessage></m:ResponseMessages></m:FindItemResponse></s:Body></s:Envelope>`, items)
		case strings.Contains(body, "<m:GetItem>"):
			getCalls++
			if strings.Contains(body, `Id="mail-moved"`) {
				mail := "From: Sender <sender@example.test>\r\nTo: Owner <owner@example.test>\r\nDate: Thu, 08 Oct 2026 11:00:00 +0000\r\nSubject: Archived update\r\nMessage-ID: <mail-moved@example.test>\r\n\r\nNeutral archived body"
				fmt.Fprintf(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="mail-moved"/><t:DateTimeReceived>2026-10-08T11:00:00Z</t:DateTimeReceived><t:LastModifiedTime>2026-10-13T10:00:00Z</t:LastModifiedTime><t:MimeContent>%s</t:MimeContent></t:Message></m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`, base64.StdEncoding.EncodeToString([]byte(mail)))
			} else {
				mail := "From: Sender <sender@example.test>\r\nTo: Owner <owner@example.test>\r\nDate: Thu, 08 Oct 2026 12:00:00 +0000\r\nSubject: Sample update\r\nMessage-ID: <mail-present@example.test>\r\n\r\nNeutral sample body"
				fmt.Fprintf(w, `<s:Envelope><s:Body><m:GetItemResponse><m:ResponseMessages><m:GetItemResponseMessage ResponseClass="Error"><m:MessageText>The specified object was not found in the store.</m:MessageText><m:ResponseCode>ErrorItemNotFound</m:ResponseCode><m:Items/></m:GetItemResponseMessage><m:GetItemResponseMessage ResponseClass="Success"><m:ResponseCode>NoError</m:ResponseCode><m:Items><t:Message><t:ItemId Id="mail-present"/><t:DateTimeReceived>2026-10-08T12:00:00Z</t:DateTimeReceived><t:MimeContent>%s</t:MimeContent></t:Message></m:Items></m:GetItemResponseMessage></m:ResponseMessages></m:GetItemResponse></s:Body></s:Envelope>`, base64.StdEncoding.EncodeToString([]byte(mail)))
			}
		default:
			t.Errorf("unexpected EWS operation")
		}
	}))
	defer upstream.Close()
	s := testServer(t)
	_, err := s.job(context.Background(), func(q *request) bool {
		source := q.insert("communication_sources", M{"id": "exchange_missing_item", "label": "Sample Exchange", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": upstream.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		if count := q.exchangeSync(source, false); count != 2 {
			t.Errorf("expected the available and moved messages to be imported, got %d", count)
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	var imported int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE source_id='exchange_missing_item' AND event_type='email'").Scan(&imported); err != nil || imported != 2 {
		t.Fatalf("available or moved message was not saved: %d %v", imported, err)
	}
	if getCalls != 2 {
		t.Fatalf("unexpected GetItem retries: %d", getCalls)
	}
}
