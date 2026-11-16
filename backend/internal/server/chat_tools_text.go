package server

import "encoding/json"

// Internal no-progress diagnostic; a completed search is not a failed call.
func (q *request) chatToolSearchNoNewProblem() string {
	return q.contactText("Поиск не обнаружил новых инструментов.", "Tool search found no new capabilities.", "工具搜索未发现新功能。")
}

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
