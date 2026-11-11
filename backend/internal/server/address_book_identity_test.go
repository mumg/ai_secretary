package server

import (
	"sync/atomic"
	"testing"
)

func TestAddressBookSharedMailboxNamesAreNotPeople(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Артём Тестов", "email": "artem@example.test"})
		// The requested name can be either an old alias or the displayed name.
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Лидия Примерная Служебная", "email": "notice-alias@example.test"})
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Артём Тестов", "email": "notice-alias@example.test"})
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Артём Тестов Сергеевич", "email": "notice-display@example.test"})
		q.observeDirectoryPerson("synthetic-notifications", M{"name": "Лидия Примерная", "email": "notice-display@example.test"})
		for _, query := range []string{"Артём Тестов", "Тестов Артём"} {
			contacts := q.localAddressBookSearch(query, 20)
			if len(contacts) != 1 || contacts[0].Email != "artem@example.test" {
				t.Fatal("notification author's name returned a service mailbox", query, contacts)
			}
		}
		// Explicit addresses and manual confirmation remain authoritative.
		if contacts := q.localAddressBookSearch("notice-alias@example.test", 20); len(contacts) != 1 {
			t.Fatal("shared mailbox cannot be found by its explicit address", contacts)
		}
		id := str(q.one(`SELECT id FROM person_directory WHERE primary_email='notice-alias@example.test'`), "id")
		q.directoryAlias(id, "name", "Артём Тестов", "", "manual")
		if contacts := q.localAddressBookSearch("Артём Тестов", 20); len(contacts) != 2 {
			t.Fatal("manual alias was hidden with conflicting source names", contacts)
		}
	})
}

func TestAddressBookExcludedLocalContactsBeforeLimit(t *testing.T) {
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{"excluded_addresses": []string{"Учебная служба <NOTICE@example.test>"}}}}, 200)
	policyJob(t, s, func(q *request) {
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Учебный Аноним", "email": "notice@example.test"})
		q.observeDirectoryPerson("synthetic-mail", M{"name": "Учебный Ясный", "email": "person@example.test"})
		contacts := q.localAddressBookSearch("Учебный", 1)
		if len(contacts) != 1 || contacts[0].Email != "person@example.test" {
			t.Fatal("excluded contact occupied the result limit", contacts)
		}
		if contacts := q.localAddressBookSearch("notice@example.test", 20); len(contacts) != 0 {
			t.Fatal("excluded address was returned by exact lookup", contacts)
		}
	})
}

func TestAddressBookExcludedExternalContactsAfterCache(t *testing.T) {
	s := testServer(t)
	var requests atomic.Int32
	up := addressBookEWS(t, "notice@example.test", "Артём Тестов", &requests, false)
	defer up.Close()
	addressBookSource(t, s, "synthetic_excluded_directory", up.URL)
	search := func() M {
		return M(call(t, s, "GET", "/api/v1/address-book/search?q=Артём", nil, 200).(map[string]any))
	}
	if contacts := addressBookContacts(search()); len(contacts) != 1 {
		t.Fatal("initial directory lookup missing", contacts)
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{"excluded_addresses": []string{"notice@example.test"}}}}, 200)
	result := search()
	if contacts := addressBookContacts(result); len(contacts) != 0 || !boolean(result, "complete") || requests.Load() != 1 {
		t.Fatal("excluded cached provider result escaped current filters", result, requests.Load())
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"analysis_filters": M{"excluded_addresses": []string{}}}}, 200)
	if contacts := addressBookContacts(search()); len(contacts) != 1 || requests.Load() != 1 {
		t.Fatal("filter change damaged cached directory facts", contacts, requests.Load())
	}
}
