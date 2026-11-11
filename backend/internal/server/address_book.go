package server

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

type addressBookPhone struct {
	Label string `json:"label"`
	Value string `json:"value"`
}
type addressBookContactData struct {
	ExternalID string             `json:"external_id,omitempty"`
	Name       string             `json:"name"`
	Email      string             `json:"email"`
	Login      string             `json:"login,omitempty"`
	Company    string             `json:"company,omitempty"`
	Department string             `json:"department,omitempty"`
	JobTitle   string             `json:"job_title,omitempty"`
	Phones     []addressBookPhone `json:"phones,omitempty"`
}
type addressBookContact struct {
	addressBookContactData
	ProviderID       string  `json:"provider_id"`
	ProviderLabel    string  `json:"provider_label"`
	PersonID         string  `json:"person_id,omitempty"`
	CloseCircle      bool    `json:"close_circle"`
	CloseCircleScore float64 `json:"close_circle_score"`
}
type addressBookReply struct {
	Items     []addressBookContactData
	Truncated bool
	Error     string
}
type addressBookProvider struct {
	ID, Label, Kind, Fingerprint string
	Search                       func(context.Context, string, int) addressBookReply
}
type addressBookCached struct {
	Reply addressBookReply
	Until time.Time
}
type addressBookState struct {
	sync.Mutex
	Cache    map[string]addressBookCached
	Failures map[string]addressBookCached
	Flights  map[string]chan struct{}
}

func normalizeAddressBookContact(c addressBookContactData) (addressBookContactData, bool) {
	c.Name, c.Email, c.Login = clean(c.Name), directoryEmail(c.Email), strings.ToLower(clean(c.Login))
	if c.Email == "" || len([]rune(c.Name)) > 500 || len(c.Login) > 320 || len(c.ExternalID) > 512 || len(c.Phones) > 20 {
		return c, false
	}
	for _, v := range []string{c.Company, c.Department, c.JobTitle} {
		if len([]rune(v)) > 255 {
			return c, false
		}
	}
	c.Company, c.Department, c.JobTitle = clean(c.Company), clean(c.Department), clean(c.JobTitle)
	for i, p := range c.Phones {
		if len(p.Label) > 128 || len(p.Value) > 128 {
			return c, false
		}
		c.Phones[i] = addressBookPhone{clean(p.Label), clean(p.Value)}
	}
	return c, true
}

func (s *Server) searchAddressBookProvider(ctx context.Context, p addressBookProvider, query string) addressBookReply {
	key := hash([]string{p.ID, p.Fingerprint, strings.ToLower(query)})
	providerKey := hash([]string{p.ID, p.Fingerprint})
	for {
		s.addressBook.Lock()
		if s.addressBook.Cache == nil {
			s.addressBook.Cache = map[string]addressBookCached{}
			s.addressBook.Failures = map[string]addressBookCached{}
			s.addressBook.Flights = map[string]chan struct{}{}
		}
		if hit, ok := s.addressBook.Cache[key]; ok && time.Now().Before(hit.Until) {
			s.addressBook.Unlock()
			return hit.Reply
		}
		if hit, ok := s.addressBook.Failures[providerKey]; ok && time.Now().Before(hit.Until) {
			s.addressBook.Unlock()
			return hit.Reply
		}
		if flight := s.addressBook.Flights[key]; flight != nil {
			s.addressBook.Unlock()
			select {
			case <-flight:
				continue
			case <-ctx.Done():
				return addressBookReply{Error: "timeout"}
			}
		}
		flight := make(chan struct{})
		s.addressBook.Flights[key] = flight
		s.addressBook.Unlock()
		work, cancel := context.WithTimeout(ctx, 5*time.Second)
		result := safeAddressBookSearch(work, p, query)
		cancel()
		ttl := 30 * time.Second
		if result.Error != "" {
			ttl = 5 * time.Second
		}
		if ctx.Err() != nil {
			ttl = 0
		}
		s.addressBook.Lock()
		if len(s.addressBook.Cache) >= 512 {
			s.addressBook.Cache = map[string]addressBookCached{}
		}
		s.addressBook.Cache[key] = addressBookCached{result, time.Now().Add(ttl)}
		if result.Error != "" && ttl > 0 {
			if len(s.addressBook.Failures) >= 512 {
				s.addressBook.Failures = map[string]addressBookCached{}
			}
			s.addressBook.Failures[providerKey] = addressBookCached{result, time.Now().Add(ttl)}
		} else {
			delete(s.addressBook.Failures, providerKey)
		}
		delete(s.addressBook.Flights, key)
		close(flight)
		s.addressBook.Unlock()
		return result
	}
}

func safeAddressBookSearch(ctx context.Context, p addressBookProvider, query string) (result addressBookReply) {
	defer func() {
		if recover() != nil {
			result = addressBookReply{Error: "unavailable"}
		}
	}()
	return p.Search(ctx, query, 100)
}

func (q *request) externalAddressBookSearch(query string) ([]addressBookContact, []M, bool) {
	providers := q.addressBookProviders()
	excluded := map[string]bool{}
	for _, email := range q.addressBookExcludedAddresses() {
		excluded[email] = true
	}
	contacts, failures := []addressBookContact{}, []M{}
	type answer struct {
		Provider addressBookProvider
		Reply    addressBookReply
	}
	results := make(chan answer, len(providers))
	ctx, cancel := context.WithTimeout(q.Context, 10*time.Second)
	defer cancel()
	limit := make(chan struct{}, 8)
	for _, provider := range providers {
		go func(p addressBookProvider) {
			select {
			case limit <- struct{}{}:
				defer func() { <-limit }()
			case <-ctx.Done():
				results <- answer{p, addressBookReply{Error: "timeout"}}
				return
			}
			results <- answer{p, q.server.searchAddressBookProvider(ctx, p, query)}
		}(provider)
	}
	complete := true
	pending := map[string]addressBookProvider{}
	for _, p := range providers {
		pending[p.ID] = p
	}
	for len(pending) > 0 {
		var a answer
		select {
		case a = <-results:
			delete(pending, a.Provider.ID)
		case <-ctx.Done():
			for _, p := range pending {
				failures = append(failures, M{"provider_id": p.ID, "provider_label": p.Label, "code": "timeout"})
			}
			return contacts, failures, false
		}
		if a.Reply.Error != "" {
			failures = append(failures, M{"provider_id": a.Provider.ID, "provider_label": a.Provider.Label, "code": a.Reply.Error})
			complete = false
			continue
		}
		if a.Reply.Truncated {
			complete = false
		}
		workerProgress(q.Context)
		for _, c := range a.Reply.Items {
			if excluded[c.Email] {
				continue
			}
			contacts = append(contacts, addressBookContact{addressBookContactData: c, ProviderID: a.Provider.ID, ProviderLabel: a.Provider.Label})
		}
	}
	sort.Slice(contacts, func(i, j int) bool {
		a, b := contacts[i], contacts[j]
		return a.Email+"\x00"+a.ProviderID < b.Email+"\x00"+b.ProviderID
	})
	sort.Slice(failures, func(i, j int) bool { return str(failures[i], "provider_id") < str(failures[j], "provider_id") })
	return contacts, failures, complete
}

func (q *request) observeAddressBookContact(c addressBookContact) {
	p := M{"name": c.Name, "email": c.Email, "login": c.Login, "external_id": c.ExternalID}
	q.observeDirectoryPerson(c.ProviderID, p)
	name, login, email, external := directoryIdentity(p)
	q.exec(`UPDATE person_observations SET contact_details=$3,observed_at=now() WHERE source_id=$1 AND identity_key=$2`, c.ProviderID, hash([]string{name, login, email, external}), workflowJSON(c.addressBookContactData))
}

func (q *request) resolveDirectoryPerson(source string, p M) M {
	local := q.resolveLocalDirectoryPerson(source, p)
	if local["status"] != "unmatched" {
		return local
	}
	if q.workflowRun != nil && q.workflowRun["mode"] != "live" {
		return local
	}
	name, login, email, _ := directoryIdentity(p)
	query := email
	if query == "" {
		query = login
	}
	if query == "" && len(nameWords(name)) >= 2 {
		query = name
	}
	if len([]rune(query)) < 2 {
		return local
	}
	contacts, failures, complete := q.externalAddressBookSearch(query)
	if !complete {
		local["address_book_incomplete"] = true
		local["address_book_errors"] = failures
		return local
	}
	for _, contact := range contacts {
		q.observeAddressBookContact(contact)
	}
	return q.resolveLocalDirectoryPerson(source, p)
}

func (q *request) addressBookExcludedAddresses() []string {
	addresses := []string{}
	seen := map[string]bool{}
	for _, value := range stringsArray(obj(q.settings(), "analysis_filters")["excluded_addresses"]) {
		for _, email := range parseAddresses(value) {
			if !seen[email] {
				seen[email] = true
				addresses = append(addresses, email)
			}
		}
	}
	return addresses
}

func (q *request) localAddressBookSearch(query string, limit int) []addressBookContact {
	contacts := []addressBookContact{}
	// Automatic display_name is also source evidence: it cannot bypass the
	// shared-mailbox guard applied to aliases. A manually locked name can.
	displayEvidence := `(d.name_locked OR NOT EXISTS(SELECT 1 FROM person_aliases a WHERE a.person_id=d.id AND a.kind='name' AND NOT ` + directoryNameEvidence + `))`
	people := q.rows(`SELECT d.* FROM person_directory d
 WHERE NOT (d.primary_email=ANY($3::text[])) AND NOT EXISTS(
  SELECT 1 FROM regexp_split_to_table(lower(trim($1)), '\s+') token
  WHERE strpos(lower(d.primary_email),token)=0
   AND NOT (strpos(lower(d.display_name),token)>0 AND `+displayEvidence+`)
   AND NOT EXISTS(SELECT 1 FROM person_aliases a WHERE a.person_id=d.id
    AND strpos(lower(a.value),token)>0 AND (a.kind<>'name' OR `+directoryNameEvidence+`)))
 ORDER BY d.display_name,d.primary_email LIMIT $2`, query, limit, q.addressBookExcludedAddresses())
	for _, p := range q.rankCircle(people) {
		c := addressBookContact{addressBookContactData: addressBookContactData{Name: str(p, "display_name"), Email: str(p, "primary_email")}, PersonID: str(p, "id"), CloseCircle: boolean(p, "close_circle"), CloseCircleScore: num(p, "close_circle_score")}
		for _, row := range q.rows(`SELECT contact_details FROM person_observations WHERE email=$1 AND contact_details<>'{}'::jsonb ORDER BY observed_at DESC LIMIT 20`, c.Email) {
			var data addressBookContactData
			if json.Unmarshal(workflowJSON(row["contact_details"]), &data) == nil {
				c.Phones = append(c.Phones, data.Phones...)
				if c.Company == "" {
					c.Company = data.Company
					c.Department = data.Department
					c.JobTitle = data.JobTitle
				}
			}
		}
		contacts = append(contacts, c)
	}
	return contacts
}

func (q *request) searchAddressBook(query string, limit int) M {
	if local := q.localAddressBookSearch(query, limit+1); len(local) > 0 {
		more := len(local) > limit
		if more {
			local = local[:limit]
		}
		result := M{"items": local, "origin": "persons", "complete": true, "truncated": more, "errors": []M{}}
		if !more && len(nameWords(query)) >= 2 && local[0].CloseCircle && (len(local) == 1 || local[1].CloseCircleScore == 0 || local[0].CloseCircleScore >= 2*local[1].CloseCircleScore) {
			result["preferred_person_id"] = local[0].PersonID
		}
		return result
	}
	items, failures, complete := q.externalAddressBookSearch(query)
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	return M{"items": items, "origin": "address_books", "complete": complete, "truncated": more || !complete, "errors": failures}
}

func (s *Server) addressBookRoutes() {
	s.route("GET /api/v1/address-book/providers", false, func(q *request) any {
		items := []M{}
		for _, p := range q.addressBookProviders() {
			items = append(items, M{"id": p.ID, "label": p.Label, "type": p.Kind})
		}
		return M{"items": items}
	})
	s.route("GET /api/v1/address-book/search", false, func(q *request) any {
		query := clean(q.r.URL.Query().Get("q"))
		textField(M{"q": query}, "q", 2, 320, true)
		limit := q.paramInt("limit", 20, 1, 100)
		return q.searchAddressBook(query, limit)
	})
	s.route("POST /api/v1/address-book/contacts", true, func(q *request) any {
		body := q.body()
		textField(body, "provider_id", 1, 128, true)
		textField(body, "email", 3, 320, true)
		email := directoryEmail(str(body, "email"))
		if email == "" {
			fail(422, "Некорректный почтовый адрес")
		}
		for _, p := range q.addressBookProviders() {
			if p.ID != str(body, "provider_id") {
				continue
			}
			result := q.server.searchAddressBookProvider(q.Context, p, email)
			if result.Error != "" {
				fail(502, "Адресная книга недоступна")
			}
			for _, c := range result.Items {
				if c.Email == email {
					q.observeAddressBookContact(addressBookContact{addressBookContactData: c, ProviderID: p.ID})
					return q.one("SELECT * FROM person_directory WHERE primary_email=$1", email)
				}
			}
			fail(404, "Контакт не найден")
		}
		fail(404, "Адресная книга не найдена")
		return nil
	})
}

func addressBookError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "timeout"
	}
	return "unavailable"
}
