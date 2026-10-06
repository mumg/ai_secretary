package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckMailAuthenticatesAndListsRecentInbox(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		username, password, ok := r.BasicAuth()
		if !ok || username != "reader@example.test" || password != "test-password" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		operation := string(body)
		if !strings.Contains(operation, `Version="Exchange2013_SP1"`) || strings.Contains(operation, "<t:Mailbox>") {
			t.Errorf("unexpected EWS envelope or mailbox: %s", operation)
		}
		switch {
		case strings.Contains(operation, "<m:GetFolder>"):
			if !strings.Contains(operation, `<t:DistinguishedFolderId Id="inbox"/>`) {
				t.Error("authenticated user's inbox was not requested")
			}
			_, _ = io.WriteString(w, `<Envelope><ResponseCode>NoError</ResponseCode></Envelope>`)
		case strings.Contains(operation, "<m:FindItem "):
			if !strings.Contains(operation, `MaxEntriesReturned="10"`) || !strings.Contains(operation, `Order="Descending"`) {
				t.Error("latest ten messages not requested")
			}
			_, _ = io.WriteString(w, `<Envelope><ResponseCode>NoError</ResponseCode><RootFolder><Items><Message><ItemId Id="example-1"/></Message></Items></RootFolder></Envelope>`)
		case strings.Contains(operation, "<m:GetItem>"):
			if !strings.Contains(operation, `<t:ItemId Id="example-1"/>`) || !strings.Contains(operation, `<t:IncludeMimeContent>true</t:IncludeMimeContent>`) {
				t.Error("connector-style GetItem was not requested")
			}
			_, _ = io.WriteString(w, `<Envelope><ResponseCode>NoError</ResponseCode><Items><Message><ItemId Id="example-1"/><Subject>Training update</Subject><DateTimeReceived>2026-01-01T12:00:00Z</DateTimeReceived><From><Mailbox><EmailAddress>sender@example.test</EmailAddress></Mailbox></From></Message></Items></Envelope>`)
		default:
			t.Errorf("unexpected EWS operation: %s", operation)
		}
	}))
	defer server.Close()
	cfg := input{URL: server.URL, Username: "reader@example.test", Password: "test-password", AuthType: "basic"}
	messages, err := checkMail(context.Background(), cfg)
	if err != nil || requests != 3 || len(messages) != 1 || messages[0].Subject != "Training update" || messages[0].From.Mailbox.Address != "sender@example.test" {
		t.Fatalf("messages=%v requests=%d err=%v", messages, requests, err)
	}
	cfg.Password = "wrong-password"
	if _, err := checkMail(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("invalid credentials accepted: %v", err)
	}
}

func TestCheckMailRejectsEWSFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `<Envelope><ResponseCode>ErrorAccessDenied</ResponseCode></Envelope>`)
	}))
	defer server.Close()
	_, err := checkMail(context.Background(), input{URL: server.URL, AuthType: "noauth"})
	if err == nil || !strings.Contains(err.Error(), "ErrorAccessDenied") {
		t.Fatalf("EWS failure reported as success: %v", err)
	}
}

func TestValidateNeedsNoMailboxAddress(t *testing.T) {
	cfg := input{URL: defaultEWSURL, Username: "reader", Password: "password"}
	if err := validate(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.AuthType != "ntlm" {
		t.Fatalf("unexpected auth type: %q", cfg.AuthType)
	}
}
