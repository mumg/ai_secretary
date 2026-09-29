package server

import "strings"

func technicalExchangeAddress(value string) bool {
	address := strings.ToUpper(strings.TrimSpace(value))
	address = strings.TrimPrefix(strings.TrimPrefix(address, "X500:"), "EX:")
	return strings.HasPrefix(address, "/O=") && strings.Contains(address, "/OU=") && strings.Contains(address, "/CN=")
}

func meetingPerson(value any) M {
	return obj(M{"person": value}, "person")
}

func technicalMeetingPerson(value any) bool {
	person := meetingPerson(value)
	name := strings.TrimSpace(str(person, "name"))
	return technicalExchangeAddress(name) || (name == "" && (technicalExchangeAddress(str(person, "address")) || technicalExchangeAddress(str(person, "email"))))
}

// Exchange may return a real person's display name with a legacy X.500 address.
// Keep the person while stripping the address; only nameless legacy recipients are placeholders.
func displayMeetingPerson(value any) (M, bool) {
	person := copyMap(meetingPerson(value))
	if technicalMeetingPerson(person) {
		return nil, false
	}
	if technicalExchangeAddress(str(person, "address")) {
		delete(person, "address")
	}
	if technicalExchangeAddress(str(person, "email")) {
		delete(person, "email")
	}
	return person, strings.TrimSpace(str(person, "name")) != "" || strings.TrimSpace(str(person, "address")) != "" || strings.TrimSpace(str(person, "email")) != ""
}

func meetingAttendees(value any) []any {
	switch attendees := value.(type) {
	case []any:
		return attendees
	case []M:
		out := make([]any, 0, len(attendees))
		for _, attendee := range attendees {
			out = append(out, attendee)
		}
		return out
	default:
		return nil
	}
}

func (q *request) ownMeetingAddresses() map[string]bool {
	names, addresses := q.identity()
	own := make(map[string]bool, len(addresses)+len(names))
	for _, address := range addresses {
		own[strings.ToLower(strings.TrimSpace(address))] = true
	}
	for _, name := range names {
		if len(strings.Fields(name)) >= 2 {
			own["name:"+normalizeName(name)] = true
		}
	}
	return own
}

// meetingForDisplay also handles rows imported before Exchange address filtering.
func meetingForDisplay(meeting M, own map[string]bool) (M, bool) {
	visible := copyMap(meeting)
	self, other, technicalRemoved := false, false, false
	include := func(value any) (M, bool) {
		if value == nil {
			return nil, false
		}
		person, ok := displayMeetingPerson(value)
		if !ok {
			technicalRemoved = true
			return nil, false
		}
		address := strings.ToLower(strings.TrimSpace(str(person, "address")))
		if address == "" {
			address = strings.ToLower(strings.TrimSpace(str(person, "email")))
		}
		name := strings.TrimSpace(str(person, "name"))
		if (address != "" && own[address]) || (name != "" && own["name:"+normalizeName(name)]) {
			self = true
		} else {
			other = true
		}
		return person, true
	}
	if person, ok := include(meeting["organizer"]); ok {
		visible["organizer"] = person
	} else {
		visible["organizer"] = nil
	}
	attendees := []any{}
	for _, attendee := range meetingAttendees(meeting["attendees"]) {
		if person, ok := include(attendee); ok {
			attendees = append(attendees, person)
		}
	}
	visible["attendees"] = attendees
	return visible, other || (!self && !technicalRemoved)
}
