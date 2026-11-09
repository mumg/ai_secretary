package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func addressBookSource(t *testing.T, s *Server, id, url string) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": id, "label": "Synthetic " + id, "source_type": "exchange", "enabled": true, "settings": M{"ews_url": url, "auth_type": "noauth"}})
	})
}
func addressBookEWS(t *testing.T, email, name string, calls *atomic.Int32, truncated bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body := string(must(io.ReadAll(r.Body)))
		if !strings.Contains(body, `SearchScope="ContactsActiveDirectory"`) || !strings.Contains(body, `ReturnFullContactData="true"`) {
			t.Error("address book must search both contacts and directory")
		}
		resolution := ""
		if email != "" {
			resolution = `<t:Resolution><t:Mailbox><t:Name>` + esc(name) + `</t:Name><t:EmailAddress>` + esc(email) + `</t:EmailAddress><t:RoutingType>SMTP</t:RoutingType><t:MailboxType>Mailbox</t:MailboxType></t:Mailbox><t:Contact><t:DisplayName>` + esc(name) + `</t:DisplayName><t:CompanyName>Synthetic Company</t:CompanyName><t:Department>Engineering</t:Department><t:PhoneNumbers><t:Entry Key="BusinessPhone">+10000000001</t:Entry></t:PhoneNumbers></t:Contact></t:Resolution>`
		}
		code := "NoError"
		if email == "" {
			code = "ErrorNameResolutionNoResults"
		}
		fmt.Fprintf(w, `<s:Envelope><s:Body><m:ResolveNamesResponse><m:ResponseMessages><m:ResolveNamesResponseMessage><m:ResponseCode>%s</m:ResponseCode><m:ResolutionSet IncludesLastItemInRange="%t">%s</m:ResolutionSet></m:ResolveNamesResponseMessage></m:ResponseMessages></m:ResolveNamesResponse></s:Body></s:Envelope>`, code, !truncated, resolution)
	}))
}
func TestAddressBookLocalFirstAndExchangeImport(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_exchange", up.URL)
	call(t, s, "POST", "/api/v1/persons", M{"name": "Павел Примеров", "email": "pavel@example.test"}, 200)
	local := M(call(t, s, "GET", "/api/v1/address-book/search?q=Павел", nil, 200).(map[string]any))
	local = M(call(t, s, "GET", "/api/v1/address-book/search?q=Примеров%20Павел", nil, 200).(map[string]any))
	if local["origin"] != "persons" || requests.Load() != 0 {
		t.Fatal("local directory did not avoid external lookup")
	}
	external := M(call(t, s, "GET", "/api/v1/address-book/search?q=Ирина", nil, 200).(map[string]any))
	contacts := addressBookContacts(external)
	if len(contacts) != 1 || contacts[0].Email != "irina@example.test" || len(contacts[0].Phones) != 1 || !boolean(external, "complete") {
		t.Fatal("Exchange contact fields missing", external)
	}
	imported := M(call(t, s, "POST", "/api/v1/address-book/contacts", M{"provider_id": "synthetic_exchange", "email": "irina@example.test"}, 200).(map[string]any))
	if imported["primary_email"] != "irina@example.test" {
		t.Fatal("contact not imported")
	}
	before := requests.Load()
	_ = call(t, s, "GET", "/api/v1/address-book/search?q=Ирина", nil, 200)
	if requests.Load() != before {
		t.Fatal("imported contact not served locally")
	}
	people := M(call(t, s, "GET", "/api/v1/persons?q=Ирина", nil, 200).(map[string]any))
	if len(workflowRecords(workflowRecords(people["items"])[0]["contact_details"])) != 1 {
		t.Fatal("contact details not retained")
	}
	call(t, s, "PATCH", "/api/v1/persons/"+str(imported, "id"), M{"name": "Ручное имя"}, 200)
	again := M(call(t, s, "POST", "/api/v1/address-book/contacts", M{"provider_id": "synthetic_exchange", "email": "irina@example.test"}, 200).(map[string]any))
	if again["display_name"] != "Ручное имя" {
		t.Fatal("address book overwrote a manual name")
	}
}
func TestAddressBookChecksEveryProviderAndPreservesAmbiguity(t *testing.T) {
	s := testServer(t)
	var first, second atomic.Int32
	a := addressBookEWS(t, "first@example.test", "Ирина Образцова", &first, false)
	defer a.Close()
	b := addressBookEWS(t, "second@example.test", "Ирина Образцова", &second, false)
	defer b.Close()
	addressBookSource(t, s, "synthetic_a", a.URL)
	addressBookSource(t, s, "synthetic_b", b.URL)
	result := M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Ирина Образцова"}}, 200).(map[string]any))
	if result["status"] != "ambiguous" || len(workflowRecords(result["candidates"])) != 2 || first.Load() != 1 || second.Load() != 1 {
		t.Fatal("not all providers participated", result)
	}
	// A local ambiguity is itself a result and must not trigger a new lookup.
	_ = call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Ирина Образцова"}}, 200)
	if first.Load() != 1 || second.Load() != 1 {
		t.Fatal("local ambiguity was overridden externally")
	}
}
func TestAddressBookFailuresAndTruncationCannotCreateFalseUniquePerson(t *testing.T) {
	for _, truncated := range []bool{false, true} {
		t.Run(fmt.Sprint(truncated), func(t *testing.T) {
			s := testServer(t)
			var requests atomic.Int32
			good := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &requests, truncated)
			defer good.Close()
			addressBookSource(t, s, "synthetic_good", good.URL)
			if !truncated {
				bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
				defer bad.Close()
				addressBookSource(t, s, "synthetic_unavailable", bad.URL)
			}
			result := M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Ирина Образцова"}}, 200).(map[string]any))
			if result["status"] != "unmatched" || !boolean(result, "address_book_incomplete") {
				t.Fatal("partial results resolved a recipient", result)
			}
			policyJob(t, s, func(q *request) {
				if num(q.one("SELECT count(*) n FROM person_directory"), "n") != 0 {
					t.Fatal("partial lookup polluted the local directory")
				}
			})
		})
	}
}
func TestAddressBookDisabledSourcesAndNegativeCache(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "", "", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_missing", up.URL)
	for range 2 {
		_ = call(t, s, "GET", "/api/v1/address-book/search?q=Missing", nil, 200)
	}
	if requests.Load() != 1 {
		t.Fatal("negative cache did not bound repeated lookups", requests.Load())
	}
	policySQL(t, s, "UPDATE communication_sources SET enabled=false WHERE id='synthetic_missing'")
	_ = call(t, s, "GET", "/api/v1/address-book/search?q=Other", nil, 200)
	if requests.Load() != 1 {
		t.Fatal("disabled address book queried")
	}
	call(t, s, "GET", "/api/v1/address-book/search?q=", nil, 422)
}
func TestAddressBookChatFindsRealRecipientsWithoutInventedEmail(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_exchange", up.URL)
	var plans atomic.Int32
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			return M{"category": "tools"}
		}
		if input["user_request"] != nil {
			plans.Add(1)
			if len(workflowRecords(input["observations"])) == 0 {
				return M{"action": "call", "tool_id": "core.address_book.search", "arguments": M{"query": "Ирина Образцова"}}
			}
			return M{"action": "answer", "answer": "Ирина Образцова · irina@example.test"}
		}
		t.Error("address lookup unexpectedly searched the message archive")
		return M{}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Найди адрес Ирины Образцовой"}, 202).(map[string]any))
	if !s.processChat(context.Background()) {
		t.Fatal("chat did not execute")
	}
	pumpToolWorkflow(t, s, 12)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "irina@example.test") || plans.Load() != 2 || requests.Load() != 1 {
		t.Fatal("chat did not use the address book", row)
	}
}

func TestAddressBookExplicitEmailCannotBeReplacedByName(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_exchange", up.URL)
	result := M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Ирина Образцова", "email": "another@example.test"}}, 200).(map[string]any))
	if result["status"] != "unmatched" {
		t.Fatal("explicit unknown email was replaced", result)
	}
}
func TestAddressBookCacheInvalidatesWithSourceSettings(t *testing.T) {
	s := testServer(t)
	var missing, found atomic.Int32
	a := addressBookEWS(t, "", "", &missing, false)
	defer a.Close()
	b := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &found, false)
	defer b.Close()
	addressBookSource(t, s, "synthetic_exchange", a.URL)
	_ = call(t, s, "GET", "/api/v1/address-book/search?q=Ирина", nil, 200)
	policySQL(t, s, "UPDATE communication_sources SET settings=jsonb_set(settings::jsonb,'{ews_url}',to_jsonb($1::text)),updated_at=now() WHERE id='synthetic_exchange'", b.URL)
	result := M(call(t, s, "GET", "/api/v1/address-book/search?q=Ирина", nil, 200).(map[string]any))
	if len(addressBookContacts(result)) != 1 || missing.Load() != 1 || found.Load() != 1 {
		t.Fatal("old negative cache hid changed source", result)
	}
}
func TestAddressBookWorkflowToolIsReadOnlyAndSimulationDoesNotSearch(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_exchange", up.URL)
	policyJob(t, s, func(q *request) {
		node := workflowNode{ID: "contacts", Type: "core.address_book.search", Parameters: M{"query": "Ирина Образцова"}}
		env := M{"context": M{}}
		q.workflowExecuteNode(node, env, M{}, M{"mode": "simulate"})
		if requests.Load() != 0 || !boolean(obj(obj(env, "context"), "address_book"), "simulated") {
			t.Fatal("simulation contacted a real provider")
		}
		q.workflowExecuteNode(node, env, M{}, M{"mode": "live"})
		if len(addressBookContacts(obj(obj(env, "context"), "address_book"))) != 1 || requests.Load() != 1 {
			t.Fatal("workflow tool did not return contacts")
		}
	})
}
func TestAddressBookRejectsIncompletePluginRecords(t *testing.T) {
	for _, raw := range []string{`{"email":"test@example.test"}`, `{"name":null,"email":"test@example.test"}`, `{"name":"Synthetic","email":"test@example.test","phones":null}`, `{"name":"Synthetic","email":"test@example.test","phones":[{"label":"Business"}]}`, `{"name":"Synthetic","email":"test@example.test","secret":"private"}`} {
		if _, valid := decodeAddressBookContact([]byte(raw)); valid {
			t.Fatal("invalid plugin contact accepted", raw)
		}
	}
}

func TestAddressBookTimeoutKeepsOtherProviderResultsAndDoesNotPoisonCache(t *testing.T) {
	s := testServer(t)
	var goodCalls atomic.Int32
	good := addressBookEWS(t, "irina@example.test", "Ирина Образцова", &goodCalls, false)
	defer good.Close()
	addressBookSource(t, s, "synthetic_good", good.URL)
	policyJob(t, s, func(q *request) {
		providers := q.addressBookProviders()
		blocked := addressBookProvider{ID: "synthetic_slow", Label: "Synthetic slow", Fingerprint: "1", Search: func(ctx context.Context, _ string, _ int) addressBookReply {
			<-ctx.Done()
			return addressBookReply{Error: "timeout"}
		}}
		q.addressBookPlans = append(providers, blocked)
		original := q.Context
		ctx, cancel := context.WithTimeout(original, 200*time.Millisecond)
		q.Context = ctx
		began := time.Now()
		contacts, _, complete := q.externalAddressBookSearch("Ирина")
		cancel()
		q.Context = original
		if complete || len(contacts) != 1 || time.Since(began) > time.Second {
			t.Fatal("timed-out source blocked healthy results", complete, len(contacts))
		}
	})
	// A caller cancellation must not become a provider-wide negative cache.
	p := addressBookProvider{ID: "synthetic_cancel", Fingerprint: "1", Search: func(ctx context.Context, _ string, _ int) addressBookReply {
		if ctx.Err() != nil {
			return addressBookReply{Error: "timeout"}
		}
		return addressBookReply{Items: []addressBookContactData{{Name: "Synthetic", Email: "synthetic@example.test"}}}
	}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = s.searchAddressBookProvider(ctx, p, "First")
	if got := s.searchAddressBookProvider(context.Background(), p, "Second"); got.Error != "" || len(got.Items) != 1 {
		t.Fatal("cancellation poisoned provider cache")
	}
}

func TestAddressBookChatRejectsModelInventedAddress(t *testing.T) {
	s := testServer(t)
	// TODO(program mode): rewrite as a program; today it only proves that
	// the legacy stepwise call is rejected before any address book request.
	chatWorkflowRejectLegacy(s)
	var requests atomic.Int32
	up := addressBookEWS(t, "invented@example.test", "Synthetic Person", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_exchange", up.URL)
	chatWorkflowModel(t, s, func(input M) any {
		if input["classification_only"] == true {
			return M{"category": "tools"}
		}
		if len(workflowRecords(input["observations"])) == 0 {
			return M{"action": "call", "tool_id": "core.address_book.search", "arguments": M{"query": "invented@example.test"}}
		}
		return M{"action": "answer", "answer": "Уточните имя сотрудника."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Найди почту вымышленного сотрудника"}, 202).(map[string]any))
	if !s.processChat(context.Background()) {
		t.Fatal("chat did not execute")
	}
	pumpToolWorkflow(t, s, 12)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || strings.Contains(str(row, "answer"), "invented@example.test") || requests.Load() != 0 {
		t.Fatal("model invented a recipient address")
	}
}
