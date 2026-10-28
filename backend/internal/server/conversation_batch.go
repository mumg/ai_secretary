package server

import (
	"fmt"
	"strings"
)

// A provider can repeat the full chat membership on every message. Intern exact
// records across both history and the new batch so that document fragments do
// not inherit an oversized, unsplittable metadata envelope. Roles and directory
// matches are part of the record: namesakes and different roles stay distinct.
// Input lists are the typed records assembled by summarizeChatThread. Avoid a
// JSON round trip here: numeric identifiers must retain their exact values.
// The archive and caller-owned messages are never modified.
func compactConversationParticipants(input M) M {
	result := copyMap(input)
	people, refs := M{}, map[string]string{}
	for _, field := range []string{"messages", "context_messages"} {
		messages := []M{}
		for _, original := range input[field].([]M) {
			message := copyMap(original)
			if original["participants"] != nil {
				ids := []string{}
				for _, person := range original["participants"].([]M) {
					key := hash(person)
					id := refs[key]
					if id == "" {
						id = fmt.Sprintf("P%d", len(people)+1)
						refs[key], people[id] = id, person
					}
					ids = append(ids, id)
				}
				delete(message, "participants")
				message["participant_refs"] = ids
			}
			messages = append(messages, message)
		}
		result[field] = messages
	}
	if len(people) > 0 {
		result["participants_by_ref"] = people
	}
	return result
}

// Senders are source facts. An explicitly supplied sender takes precedence over
// any legacy from-role; recipients must never become inferred message authors.
func conversationSender(author string, participants []M) M {
	var sender M
	for _, person := range participants {
		if str(person, "role") == "from" {
			if sender != nil {
				return M{"name": author, "ambiguous": true}
			}
			sender = pick(person, "name", "login", "address", "email", "external_id")
		}
	}
	if sender == nil {
		sender = M{"name": author}
		if address := directoryEmail(author); address != "" {
			sender["address"] = address
		}
	}
	return sender
}

func normalizeConversationSender(message M) {
	sender := obj(message, "sender")
	if len(sender) == 0 {
		return
	}
	for key, limit := range map[string]int{"name": 512, "login": 320, "external_id": 200, "address": 320} {
		textField(sender, key, 0, limit, false)
	}
	sender = pick(sender, "name", "login", "external_id", "address")
	sender["role"] = "from"
	people := workflowRecords(message["participants"])
	found := false
	for i, person := range people {
		same := false
		if str(person, "role") == "from" {
			switch {
			case str(sender, "external_id") != "":
				same = str(sender, "external_id") == str(person, "external_id")
			case str(sender, "address") != "":
				same = strings.EqualFold(str(sender, "address"), str(person, "address"))
			case str(sender, "login") != "":
				same = str(sender, "login") == str(person, "login")
			default:
				same = str(sender, "name") != "" && str(sender, "name") == str(person, "name")
			}
		}
		if same && !found {
			for key, value := range sender {
				person[key] = value
			}
			people[i] = person
			found = true
		} else if str(person, "role") == "from" {
			delete(person, "role")
		}
	}
	if !found {
		people = append(people, sender)
	}
	message["participants"] = []any{}
	for _, person := range people {
		message["participants"] = append(message["participants"].([]any), map[string]any(person))
	}
	if str(message, "author") == "" {
		for _, key := range []string{"name", "login", "address", "external_id"} {
			if str(sender, key) != "" {
				message["author"] = sender[key]
				break
			}
		}
	}
}

type conversationSource struct {
	Event M
	Quote string
}

func conversationSources(item M, batch map[string]M, ordered []M) ([]conversationSource, bool) {
	ids := stringsArray(item["message_ids"])
	if len(ids) == 0 {
		return nil, false
	}
	wanted := map[string]bool{}
	quotes := map[string]string{}
	for _, id := range ids {
		if batch[id] == nil || wanted[id] {
			return nil, false
		}
		wanted[id] = true
	}
	for _, evidence := range workflowRecords(item["evidence"]) {
		id, quote := str(evidence, "message_id"), clean(str(evidence, "quote"))
		if !wanted[id] || quote == "" || quotes[id] != "" || !strings.Contains(clean(str(batch[id], "body")), quote) {
			return nil, false
		}
		quotes[id] = quote
	}
	sources := []conversationSource{}
	for _, event := range ordered {
		key := str(event, "external_id")
		if wanted[key] {
			if quotes[key] == "" {
				return nil, false
			}
			sources = append(sources, conversationSource{batch[key], quotes[key]})
		}
	}
	return sources, len(sources) == len(ids)
}

func (q *request) linkConversationSources(kind string, id any, sources []conversationSource) {
	column := "task_id"
	if kind == "delegation" {
		column = "delegation_id"
	}
	for _, source := range sources {
		q.exec("INSERT INTO conversation_action_sources("+column+",event_id,evidence) VALUES($1,$2,$3) ON CONFLICT("+column+",event_id) DO UPDATE SET evidence=excluded.evidence", id, source.Event["id"], source.Quote)
	}
}
func (q *request) conversationActionSources(kind string, id any) []M {
	column := "task_id"
	if kind == "delegation" {
		column = "delegation_id"
	}
	return q.rows(`SELECT e.id AS event_id,e.external_id AS message_id,e.author,e.occurred_at,s.evidence
 FROM conversation_action_sources s JOIN communication_events e ON e.id=s.event_id WHERE s.`+column+`=$1 ORDER BY e.occurred_at,e.id`, id)
}
