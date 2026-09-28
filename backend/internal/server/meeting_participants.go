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
	return technicalExchangeAddress(str(person, "address")) || technicalExchangeAddress(str(person, "email")) || technicalExchangeAddress(str(person, "name"))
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
	_, addresses := q.identity()
	own := make(map[string]bool, len(addresses))
	for _, address := range addresses {
		own[strings.ToLower(strings.TrimSpace(address))] = true
	}
	return own
}

// meetingForDisplay also handles rows imported before Exchange address filtering.
func meetingForDisplay(meeting M, own map[string]bool) (M, bool) {
	visible := copyMap(meeting)
	self, other, technicalRemoved := false, false, false
	include := func(value any) bool {
		if value == nil {
			return false
		}
		if technicalMeetingPerson(value) {
			technicalRemoved = true
			return false
		}
		person := meetingPerson(value)
		address := strings.ToLower(strings.TrimSpace(str(person, "address")))
		if address == "" {
			address = strings.ToLower(strings.TrimSpace(str(person, "email")))
		}
		if address == "" && strings.TrimSpace(str(person, "name")) == "" {
			return false
		}
		if address != "" && own[address] {
			self = true
		} else {
			other = true
		}
		return true
	}
	if !include(meeting["organizer"]) {
		visible["organizer"] = nil
	}
	attendees := []any{}
	for _, attendee := range meetingAttendees(meeting["attendees"]) {
		if include(attendee) {
			attendees = append(attendees, attendee)
		}
	}
	visible["attendees"] = attendees
	return visible, other || (!self && !technicalRemoved)
}
