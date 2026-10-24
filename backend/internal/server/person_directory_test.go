package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPersonDirectoryCrossSourceAndAmbiguity(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		defer func() {
			if v := recover(); v != nil {
				t.Errorf("directory failure: %v", v)
				panic(v)
			}
		}()
		q.observeDirectoryPerson("exchange", M{"name": "Примеров Андрей Сергеевич", "address": "andrey.primerov@example.test"})
		q.observeDirectoryPerson("mts", M{"name": "andrey.primerov", "login": "andrey.primerov", "external_id": "synthetic-user"})
		for _, p := range []M{{"name": "Андрей Примеров"}, {"login": "andrey.primerov"}, {"external_id": "synthetic-user"}, {"login": "ANDREY.PRIMEROV@EXAMPLE.TEST"}} {
			m := q.resolveDirectoryPerson("mts", p)
			if m["status"] != "matched" || obj(m, "person")["primary_email"] != "andrey.primerov@example.test" {
				t.Fatal(m)
			}
		}
		if m := q.resolveDirectoryPerson("another-source", M{"external_id": "synthetic-user"}); m["status"] != "unmatched" {
			t.Fatal("Source-local ID escaped its namespace", m)
		}
		if m := q.resolveDirectoryPerson("mts", M{"name": "Андрей"}); m["status"] != "unmatched" {
			t.Fatal("First name alone matched", m)
		}
		if m := q.resolveDirectoryPerson("mts", M{"name": "Андрей Примеров", "email": "someone-else@example.test"}); m["status"] != "unmatched" {
			t.Fatal("An explicit unknown email was replaced by a name match", m)
		}
		weak := q.enrichDirectoryPerson("mts", M{"name": "Андрей Примеров"})
		if weak["address"] != "andrey.primerov@example.test" {
			t.Fatal(weak)
		}
		q.observeDirectoryPerson("exchange", M{"name": "Андрей Примеров", "email": "different@example.test"})
		if m := q.resolveDirectoryPerson("mts", M{"name": "Андрей Примеров"}); m["status"] != "ambiguous" {
			t.Fatal("Homonyms were merged", m)
		}
		q.observeDirectoryPerson("exchange", M{"name": "Дмитрий Образцов", "email": "andrey.primerov@other.example.test"})
		if m := q.resolveDirectoryPerson("mts", M{"login": "andrey.primerov"}); m["status"] != "ambiguous" {
			t.Fatal("Same local login across domains merged", m)
		}
		if m := q.enrichDirectoryPerson("mts", M{"name": "Андрей Примеров"}); m["address"] != nil {
			t.Fatal("Ambiguous name received an address", m)
		}
		if count := num(q.one(`SELECT count(*) AS n FROM person_directory`), "n"); count != 3 {
			t.Fatal("Explicit emails unexpectedly merged", count)
		}
	})
}

func TestPersonDirectorySharedMailboxDoesNotIdentifyAuthors(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Примеров Павел Сергеевич", "email": "pavel@example.test"})
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Павел Примеров", "email": "pavel@example.test"})
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Павел Примеров", "email": "notifications@example.test"})
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Ирина Образцова", "email": "notifications@example.test"})
		q.observeDirectoryPerson("synthetic-chat", M{"name": "Павел Примеров", "email": "pavel@example.test", "external_id": "synthetic-profile"})
		for _, p := range []M{{"name": "Павел Примеров"}, {"name": "Примеров Павел"}, {"email": "pavel@example.test"}, {"external_id": "synthetic-profile"}} {
			match := q.resolveDirectoryPerson("synthetic-chat", p)
			if match["status"] != "matched" || obj(match, "person")["primary_email"] != "pavel@example.test" {
				t.Error("notification mailbox created a false competing identity", match)
			}
		}
		if match := q.resolveDirectoryPerson("synthetic-chat", M{"name": "Ирина Образцова"}); match["status"] != "unmatched" {
			t.Error("notification author's name identified the service mailbox", match)
		}
		for _, candidate := range q.directoryNameSuggestions("Павел Примиров") {
			if candidate["primary_email"] == "notifications@example.test" {
				t.Error("notification mailbox leaked into spelling suggestions", candidate)
			}
		}
		mailbox := q.resolveDirectoryPerson("synthetic-chat", M{"email": "notifications@example.test"})
		if mailbox["status"] != "matched" {
			t.Fatal("explicit mailbox address was discarded", mailbox)
		}
		id := str(obj(mailbox, "person"), "id")
		if num(q.one(`SELECT count(*) AS n FROM person_aliases WHERE person_id=$1 AND kind='name'`, id), "n") != 2 {
			t.Fatal("source name evidence was deleted")
		}
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Павел Примеров", "email": "homonym@example.test"})
		if match := q.resolveDirectoryPerson("synthetic-chat", M{"name": "Павел Примеров"}); match["status"] != "ambiguous" || len(workflowRecords(match["candidates"])) != 2 {
			t.Error("actual homonym ambiguity was lost", match)
		}
		q.directoryAlias(id, "name", "Ирина Образцова", "", "manual")
		q.directoryAlias(id, "name", "Ирина Образцова", "", "source")
		if match := q.resolveDirectoryPerson("synthetic-chat", M{"name": "Ирина Образцова"}); match["status"] != "matched" || obj(match, "person")["id"] != id {
			t.Error("manual confirmation was ignored or overwritten by source import", match)
		}
		if match := q.resolveDirectoryPerson("synthetic-chat", M{"name": "Павел Примеров"}); len(workflowRecords(match["candidates"])) != 2 {
			t.Error("one manual alias re-enabled other unconfirmed mailbox names", match)
		}
		// A shared short form must not hide incompatible full names.
		for _, name := range []string{"Олег Тестов", "Тестов Олег Игоревич", "Тестов Олег Петрович"} {
			q.observeDirectoryPerson("synthetic-notifications", M{"name": name, "email": "another-notifier@example.test"})
		}
		if match := q.resolveDirectoryPerson("synthetic-chat", M{"name": "Олег Тестов"}); match["status"] != "unmatched" {
			t.Error("short alias hid conflicting full identities", match)
		}
	})
}

func TestPersonDirectoryBackfillAndTranscriptChecks(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/directory-exchange", M{"label": "Synthetic Exchange"}, 200)
	call(t, s, "PUT", "/api/v1/external-task-sources/directory-mts", M{"label": "Synthetic chats"}, 200)
	var transcript M
	body := "00:01:00 · synthetic.login\nОбсудили каталог. Ольга Образцова подготовит схему.\n\n00:02:00 · Сергей Тестов\nСогласуем сроки."
	policyJob(t, s, func(q *request) {
		q.createEvent(M{"source_id": "directory-exchange", "source_type": "exchange", "external_id": "mail-1", "event_type": "email", "author": "Андрей Примеров <synthetic.login@example.test>", "participants": []M{{"name": "Ольга Образцова", "address": "olga@example.test"}}, "body": "Synthetic mail", "content_hash": "mail-1", "occurred_at": time.Now().UTC()})
		transcript = q.createEvent(M{"source_id": "directory-mts", "source_type": "plugin", "external_id": "transcript-1", "thread_external_id": "synthetic-transcript", "event_type": "meeting_transcript", "participants": []M{{"name": "synthetic.login", "login": "synthetic.login", "external_id": "speaker-1"}, {"name": "Сергей Тестов"}}, "body": body, "content_hash": "transcript-1", "occurred_at": time.Now().UTC()})
		q.storeTranscriptUtterances(transcript["id"], "transcript-1", []any{map[string]any{"speaker_id": "speaker-1", "speaker_name": "synthetic.login", "text": "Обсудили каталог."}})
		q.observeDirectoryPerson("exchange", M{"name": "Сергей Тестов", "address": "sergey-a@example.test"})
		q.observeDirectoryPerson("exchange", M{"name": "Сергей Тестов", "address": "sergey-b@example.test"})
	})
	if !s.processPersonDirectory(context.Background()) {
		t.Fatal("Historical directory records not processed")
	}
	if s.processPersonDirectory(context.Background()) {
		t.Fatal("Unchanged source facts repeatedly backfilled")
	}
	policyJob(t, s, func(q *request) {
		checks := q.transcriptPersonChecks(transcript)
		matched, ambiguous, mention := false, false, false
		for _, c := range checks {
			p := obj(c, "original")
			matched = matched || c["status"] == "matched" && obj(c, "person")["primary_email"] == "synthetic.login@example.test"
			ambiguous = ambiguous || c["status"] == "ambiguous" && p["name"] == "Сергей Тестов"
			mention = mention || boolean(p, "mention_only") && c["status"] == "matched" && obj(c, "person")["primary_email"] == "olga@example.test"
		}
		if !matched || !ambiguous || !mention {
			t.Fatal(checks)
		}
		enriched := q.enrichDirectoryEvent(transcript)
		if roster(enriched)[0]["name"] != "Андрей Примеров" || roster(enriched)[0]["address"] != "synthetic.login@example.test" {
			t.Fatal(enriched)
		}
		context := q.messageAnalysisContext(transcript)
		if obj(context.Payload, "person_directory")["checks"] == nil || obj(context.Payload, "person_directory")["policy"] != nil {
			t.Fatal(context.Payload)
		}
		original := q.get("communication_events", transcript["id"])
		if original["body"] != body || roster(original)[0]["address"] != nil || roster(original)[0]["name"] != "synthetic.login" {
			t.Fatal("Original source facts overwritten", original)
		}
	})
	response := M(call(t, s, "GET", "/api/v1/persons/transcripts/"+str(transcript, "id"), nil, 200).(map[string]any))
	if !boolean(response, "original_preserved") || len(workflowRecords(response["checks"])) < 3 {
		t.Fatal(response)
	}
}

func TestPersonDirectoryManualAliasesAndValidation(t *testing.T) {
	s := testServer(t)
	p := M(call(t, s, "POST", "/api/v1/persons", M{"name": "Анна Примерова", "email": "anna@example.test"}, 200).(map[string]any))
	id := str(p, "id")
	call(t, s, "POST", "/api/v1/persons/"+id+"/aliases", M{"kind": "login", "value": "anna.login"}, 200)
	match := M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"login": "anna.login"}}, 200).(map[string]any))
	if match["status"] != "matched" || obj(match, "person")["id"] != id {
		t.Fatal(match)
	}
	call(t, s, "POST", "/api/v1/persons/"+id+"/aliases", M{"kind": "name", "value": "Анна"}, 422)
	other := M(call(t, s, "POST", "/api/v1/persons", M{"name": "Ирина Образцова", "email": "irina@example.test"}, 200).(map[string]any))
	call(t, s, "POST", "/api/v1/persons/"+str(other, "id")+"/aliases", M{"kind": "email", "value": "anna@example.test"}, 409)
	call(t, s, "PATCH", "/api/v1/persons/"+id, M{"name": "Анна Тестовая"}, 200)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("exchange", M{"name": "Анна Старая Фамилия", "email": "anna@example.test"})
		if name := str(q.one(`SELECT display_name FROM person_directory WHERE id=$1`, id), "display_name"); name != "Анна Тестовая" {
			t.Fatal("Source overwrote an explicit manual name", name)
		}
	})
}

func TestPersonDirectoryTranscriptChecksReachSummaryModel(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/external-task-sources/person-transcript-model", M{"label": "Synthetic transcript"}, 200)
	captured := ""
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		messages := workflowRecords(payload["messages"])
		captured = str(messages[0], "content")
		if !strings.Contains(captured, "Андрей Примеров") || !strings.Contains(captured, "synthetic.login@example.test") || !strings.Contains(captured, "suggestions") {
			t.Error("Actual summary prompt lacks checked identities")
		}
		if !strings.Contains(str(messages[len(messages)-1], "content"), "Андрей Примиров") {
			t.Error("Original speech was rewritten")
		}
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Синтетическое резюме."}, "finish_reason": "stop"}}})
	}))
	defer model.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-person-model"}}}, 200)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("exchange", M{"name": "Андрей Примеров", "email": "synthetic.login@example.test"})
		event := q.createEvent(M{"source_id": "person-transcript-model", "source_type": "plugin", "external_id": "synthetic-transcript", "event_type": "meeting_transcript", "content_hash": "synthetic-transcript", "occurred_at": time.Now().UTC(), "body": "Андрей Примиров подготовит схему.", "participants": []M{{"name": "synthetic.login"}}})
		checks := q.transcriptPersonChecks(event)
		suggested := false
		for _, c := range checks {
			if c["status"] == "unmatched" && len(workflowRecords(c["suggestions"])) > 0 {
				suggested = true
			}
		}
		if !suggested {
			t.Fatal("ASR name discrepancy not flagged", checks)
		}
		if str(q.summarizeMeeting(event, 32768), "summary") == "" {
			t.Fatal("Summary missing")
		}
		if event["body"] != "Андрей Примиров подготовит схему." {
			t.Fatal("ASR source modified")
		}
	})
	if captured == "" {
		t.Fatal("Model was not called")
	}
}

func TestPersonDirectoryFillsAssigneeOnlyForUniqueIdentity(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("exchange", M{"name": "Ольга Образцова", "email": "olga@example.test"})
		first := q.createDelegation(M{"title": "Синтетическое поручение", "assignee_name": "Образцова Ольга", "assignee_email": ""})
		if first["assignee_email"] != "olga@example.test" {
			t.Fatal(first)
		}
		q.observeDirectoryPerson("exchange", M{"name": "Ольга Образцова", "email": "another-olga@example.test"})
		second := q.createDelegation(M{"title": "Второе синтетическое поручение", "assignee_name": "Ольга Образцова", "assignee_email": ""})
		if second["assignee_email"] != "" {
			t.Fatal("Ambiguous assignee got an address", second)
		}
		explicit := q.directoryAssignee("", M{"assignee_name": "Ольга Образцова", "assignee_email": "explicit@example.test"})
		if explicit["assignee_email"] != "explicit@example.test" {
			t.Fatal("Explicit address overwritten", explicit)
		}
	})
}

func TestPersonDirectoryLegacyPageRedirectsToSettings(t *testing.T) {
	s := testServer(t)
	response := httptest.NewRecorder()
	s.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/persons", nil))
	if response.Code != http.StatusTemporaryRedirect || response.Header().Get("Location") != "/admin#persons" {
		t.Fatal("old directory link did not open settings", response.Code, response.Header())
	}
}
