package server

import "encoding/json"

func addressBookContacts(result M) []addressBookContact {
	var contacts []addressBookContact
	_ = json.Unmarshal(workflowJSON(result["items"]), &contacts)
	return contacts
}

func (q *request) contactText(ru, en, zh string) string {
	switch q.responseLanguage() {
	case "en":
		return en
	case "zh":
		return zh
	}
	return ru
}
