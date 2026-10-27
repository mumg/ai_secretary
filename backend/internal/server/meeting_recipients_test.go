package server

import (
	"reflect"
	"testing"
)

func TestMeetingSummaryRecipientsIncludeOrganizerExceptSender(t *testing.T) {
	for _, typed := range []bool{false, true} {
		people := []M{{"address": "OWNER@example.test"}, {"address": "guest@example.test"}, {"address": "ORGANIZER@example.test"}, {"address": "guest@example.test"}, {"address": "not-an-address"}}
		var attendees any = people
		if !typed {
			attendees = meetingAttendees(people)
		}
		meeting := M{"organizer": M{"address": "organizer@example.test"}, "attendees": attendees}
		source := M{"settings": M{"primary_smtp_address": "owner@example.test"}}
		if got := meetingRecipients(meeting, source); !reflect.DeepEqual(got, []string{"organizer@example.test", "guest@example.test"}) {
			t.Fatal("organizer dropped or recipients duplicated", got)
		}
		meeting["organizer"] = M{"address": "owner@example.test"}
		meeting["attendees"] = []M{{"address": "guest@example.test"}}
		if got := meetingRecipients(meeting, source); !reflect.DeepEqual(got, []string{"guest@example.test"}) {
			t.Fatal("sender included in own summary", got)
		}
		meeting["organizer"] = M{"address": "organizer@example.test"}
		meeting["attendees"] = []M{{"address": "owner@example.test"}}
		source["settings"] = M{"username": "owner@example.test"}
		if got := meetingRecipients(meeting, source); !reflect.DeepEqual(got, []string{"organizer@example.test"}) {
			t.Fatal("sole organizer recipient lost or sender fallback failed", got)
		}
	}
}
