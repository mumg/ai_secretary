package server

import (
	"strings"
	"time"
)

const calendarMeetingAliasRows = `SELECT m.*,e.raw_headers FROM meetings m JOIN communication_events e ON e.id=m.source_event_id`

func calendarViewMeeting(meeting M) bool {
	return boolean(obj(obj(meeting, "raw_headers"), "Calendar-Event"), "calendar_view") || boolean(obj(meeting, "raw_headers"), "Calendar-View")
}

func sameMeetingOrganizer(a, b M) bool {
	one, two := obj(a, "organizer"), obj(b, "organizer")
	address := func(person M) string {
		value := str(person, "address")
		if value == "" {
			value = str(person, "email")
		}
		return strings.ToLower(strings.TrimSpace(value))
	}
	if first, second := address(one), address(two); first != "" || second != "" {
		return first != "" && first == second
	}
	first, second := normalizeName(str(one, "name")), normalizeName(str(two, "name"))
	return len(strings.Fields(first)) >= 2 && first == second
}

// Retain the immutable source rows and their result/context references. Only a
// series invitation with one verified CalendarView counterpart gets an alias.
// Separate calendar occurrences are never collapsed by title or room alone.
func calendarInvitationAliases(meetings []M) map[string]string {
	groups := map[string][]M{}
	groupKey := func(meeting M) string {
		start, end := timestamp(meeting["starts_at"]), timestamp(meeting["ends_at"])
		if start == nil || end == nil || str(meeting, "source_id") == "" || calendarSeriesID(meeting) == "" {
			return ""
		}
		return hash([]any{meeting["source_id"], calendarSeriesID(meeting), meetingTitle(str(meeting, "title")), start.UnixNano(), end.UnixNano()})
	}
	for _, meeting := range meetings {
		if calendarViewMeeting(meeting) {
			if key := groupKey(meeting); key != "" {
				groups[key] = append(groups[key], meeting)
			}
		}
	}
	aliases := map[string]string{}
	for _, invitation := range meetings {
		if calendarViewMeeting(invitation) || str(invitation, "id") == "" || str(invitation, "external_uid") != calendarSeriesID(invitation) {
			continue
		}
		matches := []M{}
		for _, occurrence := range groups[groupKey(invitation)] {
			if !sameCalendarOccurrence(invitation, occurrence) || !sameMeetingOrganizer(invitation, occurrence) {
				continue
			}
			// An older cancellation must not suppress a later restored invitation.
			if occurrence["status"] == "CANCELLED" && invitation["status"] != "CANCELLED" {
				cancelled, invited := timestamp(occurrence["last_event_at"]), timestamp(invitation["last_event_at"])
				if cancelled == nil || invited == nil || cancelled.Before(*invited) {
					continue
				}
			}
			matches = append(matches, occurrence)
		}
		if len(matches) == 1 {
			aliases[str(invitation, "id")] = str(matches[0], "id")
		}
	}
	return aliases
}

func (q *request) calendarMeetingAliases() map[string]string {
	if q.meetingAliases != nil {
		return q.meetingAliases
	}
	q.meetingAliases = calendarInvitationAliases(q.rows(calendarMeetingAliasRows))
	return q.meetingAliases
}

func (q *request) calendarMeetingSnapshot(snapshot time.Time) {
	q.meetingAliases = calendarInvitationAliases(q.rows(calendarMeetingAliasRows+" WHERE m.created_at<=$1", snapshot))
}

func (q *request) hiddenCalendarMeetingIDs() []string {
	ids := stringSet{}
	for id := range q.calendarMeetingAliases() {
		ids[id] = true
	}
	return ids.sorted()
}

func (q *request) canonicalCalendarMeetingID(id string) string {
	if canonical := q.calendarMeetingAliases()[id]; canonical != "" {
		return canonical
	}
	return id
}

func (q *request) calendarMeetingGroup(id string) []string {
	canonical := q.canonicalCalendarMeetingID(id)
	ids := stringSet{canonical: true}
	for duplicate, target := range q.calendarMeetingAliases() {
		if target == canonical {
			ids[duplicate] = true
		}
	}
	return ids.sorted()
}
