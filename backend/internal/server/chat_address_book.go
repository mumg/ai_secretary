package server

import (
	"encoding/json"
	"strings"
)

const chatAddressBookPrompt = `Составь план поиска адресатов в адресной книге. Верни queries: до пяти поисковых строк — полное имя в именительном падеже, логин или адрес, который пользователь указал явно. Не придумывай почту по имени, домену или названию компании. Учитывай уточнения пользователя из истории. Если получателя определить нельзя, верни пустой queries и конкретный question. Поиск и проверку выполняет ядро; не утверждай, что контакт уже найден, письмо отправлено или данные изменены. Обычная просьба найти адрес не является изменением процессов.`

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

func (q *request) chatAddressBook(m M, publish func(chatUpdate)) M {
	publish(chatUpdate{Stage: "contacts", Message: q.contactText("Определяю, кого искать в адресной книге", "Identifying recipients to look up", "正在确定要查找的收件人")})
	plan := must(q.analysisValue(AnalysisRequest{Purpose: "chat_address_book", Schema: "AddressBookSearchPlan", Prompt: chatAddressBookPrompt, Input: M{"user_request": m["query"], "history": fitHistory(m["history"], 8000)}}))
	queries := stringsArray(plan["queries"])
	if len(queries) == 0 {
		question := clean(str(plan, "question"))
		if question == "" {
			question = q.contactText("Уточните имя, фамилию или логин адресата.", "Please specify the recipient's name or login.", "请提供收件人的姓名或登录名。")
		}
		return chatWorkflowReply(question)
	}
	lines := []string{}
	history := strings.ToLower(str(m, "query") + " " + string(workflowJSON(m["history"])))
	for _, query := range queries {
		query = clean(query)
		if strings.Contains(query, "@") {
			email := directoryEmail(query)
			if email == "" || !strings.Contains(history, email) {
				lines = append(lines, q.contactText("Для поиска нужен указанный вами адрес или имя, а не предполагаемая почта.", "Please provide a name or an explicit address, rather than a guessed email.", "请提供姓名或明确的邮箱地址，不能猜测邮箱。"))
				continue
			}
		}
		publish(chatUpdate{Stage: "contacts", Message: q.contactText("Ищу контакты в адресных книгах", "Searching address books", "正在搜索地址簿")})
		result := q.searchAddressBook(query, 100)
		contacts := addressBookContacts(result)
		lines = append(lines, query+":")
		if !boolean(result, "complete") || boolean(result, "truncated") {
			lines = append(lines, q.contactText("Поиск неполный. Уточните запрос; уникальность адресата не подтверждена.", "The search is incomplete. Refine the query; a unique recipient has not been confirmed.", "搜索结果不完整，请细化查询；尚未确认唯一收件人。"))
		}
		seen := map[string]bool{}
		for _, c := range contacts {
			if seen[c.Email] {
				continue
			}
			seen[c.Email] = true
			parts := []string{}
			if c.Name != "" {
				parts = append(parts, c.Name)
			}
			parts = append(parts, c.Email)
			for _, value := range []string{c.Company, c.Department, c.JobTitle} {
				if value != "" {
					parts = append(parts, value)
				}
			}
			for _, phone := range c.Phones {
				parts = append(parts, phone.Label+": "+phone.Value)
			}
			lines = append(lines, "- "+strings.Join(parts, " · "))
		}
		if len(seen) == 0 && boolean(result, "complete") && !boolean(result, "truncated") {
			lines = append(lines, q.contactText("Контакты не найдены. Уточните полное имя или логин.", "No contacts found. Please specify a full name or login.", "未找到联系人，请提供完整姓名或登录名。"))
		}
		if len(seen) > 1 {
			lines = append(lines, q.contactText("Найдено несколько адресатов. Уточните, кого вы имеете в виду.", "Several recipients were found. Please clarify which person you mean.", "找到了多位收件人，请明确您指的是哪位。"))
		}
	}
	// Display the actual provider records. The model never generates addresses
	// in the final answer and this read-only tool never sends a message.
	return chatWorkflowReply(strings.Join(lines, "\n\n"))
}
