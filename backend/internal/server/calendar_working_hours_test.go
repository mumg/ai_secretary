package server

import (
	"testing"
	"time"
)

const calendarUTCWorkingHoursXML = `<WorkingHours><TimeZone><Bias>0</Bias><StandardTime><Bias>0</Bias><Month>0</Month></StandardTime><DaylightTime><Bias>0</Bias><Month>0</Month></DaylightTime></TimeZone><WorkingPeriodArray><WorkingPeriod><DayOfWeek>Monday Tuesday Wednesday Thursday Friday</DayOfWeek><StartTimeInMinutes>540</StartTimeInMinutes><EndTimeInMinutes>1080</EndTimeInMinutes></WorkingPeriod></WorkingPeriodArray></WorkingHours>`

func syntheticWorkingHours(bias int, days string, from, to int) M {
	return M{"timezone": M{"bias": bias, "StandardTime": M{"Bias": 0, "Month": 0}, "DaylightTime": M{"Bias": 0, "Month": 0}}, "periods": []M{{"days": days, "start_minutes": from, "end_minutes": to}}}
}

func syntheticWorkingPerson(email string, hours M) M {
	return M{"email": email, "status": "available", "intervals": []M{}, "working_hours": hours}
}

func syntheticWorkingSlots(start, end string, people []M, windows ...M) M {
	return commonCalendarSlots(M{"availability": M{"start": start, "end": end, "complete": true, "participants": people}, "duration_minutes": 60, "windows": windows})
}

func TestCalendarSlotsExcludeReportedEveningWindow(t *testing.T) {
	days := "Monday Tuesday Wednesday Thursday Friday"
	people := []M{syntheticWorkingPerson("first@example.test", syntheticWorkingHours(-180, days, 480, 1080)), syntheticWorkingPerson("second@example.test", syntheticWorkingHours(-180, days, 540, 1080))}
	evening := M{"start": "2026-10-27T18:00:00+03:00", "end": "2026-10-27T21:00:00+03:00"}
	nextDay := M{"start": "2026-10-28T09:00:00+03:00", "end": "2026-10-28T18:00:00+03:00"}
	result := syntheticWorkingSlots("2026-10-27T18:10:00+03:00", "2026-10-29T18:00:00+03:00", people, evening, nextDay, nextDay)
	slots := workflowRecords(result["slots"])
	if !boolean(result, "complete") || !boolean(result, "working_hours_complete") || len(slots) != 1 || slots[0]["start"] != "2026-10-28T06:00:00Z" || slots[0]["end"] != "2026-10-28T15:00:00Z" {
		t.Fatal("model window bypassed working hours or duplicated a slot", result)
	}
	result = syntheticWorkingSlots("2026-10-27T18:10:00+03:00", "2026-10-27T21:00:00+03:00", people, evening)
	if !boolean(result, "complete") || len(workflowRecords(result["slots"])) != 0 {
		t.Fatal("a wholly non-working search window produced a slot", result)
	}
}

func TestCalendarSlotsIntersectSchedulesTimezonesAndBreaks(t *testing.T) {
	hours := syntheticWorkingHours(-180, "Weekday", 540, 780)
	hours["periods"] = append(workflowRecords(hours["periods"]), M{"days": "Weekday", "start_minutes": 840, "end_minutes": 1080})
	people := []M{syntheticWorkingPerson("first@example.test", hours), syntheticWorkingPerson("second@example.test", syntheticWorkingHours(0, "Weekday", 480, 1020))}
	people[1]["intervals"] = []M{{"start": "2026-10-30T12:00:00Z", "end": "2026-10-30T13:00:00Z", "status": "busy"}}
	result := syntheticWorkingSlots("2026-10-30T00:00:00Z", "2026-11-02T19:00:00Z", people)
	want := [][2]string{{"2026-10-30T08:00:00Z", "2026-10-30T10:00:00Z"}, {"2026-10-30T11:00:00Z", "2026-10-30T12:00:00Z"}, {"2026-10-30T13:00:00Z", "2026-10-30T15:00:00Z"}, {"2026-11-02T08:00:00Z", "2026-11-02T10:00:00Z"}, {"2026-11-02T11:00:00Z", "2026-11-02T15:00:00Z"}}
	slots := workflowRecords(result["slots"])
	if len(slots) != len(want) {
		t.Fatal("working days or breaks were ignored", result)
	}
	for i, slot := range slots {
		if slot["start"] != want[i][0] || slot["end"] != want[i][1] {
			t.Fatal("participant timezone, break or busy interval was ignored", result)
		}
	}
}

func TestCalendarSlotsUnknownWorkingHoursAreIncomplete(t *testing.T) {
	for _, hours := range []M{nil, {}, syntheticWorkingHours(-180, "UnknownDay", 540, 1080), syntheticWorkingHours(-180, "Monday", -1, 1080), {"periods": []M{{"days": "Monday", "start_minutes": 540, "end_minutes": 1080}}}} {
		result := syntheticWorkingSlots("2026-10-26T00:00:00Z", "2026-10-27T00:00:00Z", []M{syntheticWorkingPerson("unknown@example.test", hours)}, M{"start": "2026-10-26T09:00:00Z", "end": "2026-10-26T18:00:00Z"})
		if boolean(result, "complete") || boolean(result, "working_hours_complete") || len(workflowRecords(result["slots"])) != 0 || len(stringsArray(result["working_hours_unknown"])) != 1 {
			t.Fatal("missing or malformed working hours treated as permission to use the full window", result)
		}
	}
}

func TestCalendarSlotsHandleDaylightSavingAndOvernightWork(t *testing.T) {
	newYork := syntheticWorkingHours(300, "Sunday", 60, 240)
	zone := obj(newYork, "timezone")
	zone["StandardTime"] = M{"Bias": 0, "Month": 11, "DayOrder": 1, "DayOfWeek": "Sunday", "Time": "02:00:00"}
	zone["DaylightTime"] = M{"Bias": -60, "Month": 3, "DayOrder": 2, "DayOfWeek": "Sunday", "Time": "02:00:00"}
	for _, tc := range []struct{ from, to, start, end string }{
		{"2026-03-08T05:00:00Z", "2026-03-08T10:00:00Z", "2026-03-08T06:00:00Z", "2026-03-08T08:00:00Z"},
		{"2026-11-01T04:00:00Z", "2026-11-01T11:00:00Z", "2026-11-01T05:00:00Z", "2026-11-01T09:00:00Z"},
	} {
		result := syntheticWorkingSlots(tc.from, tc.to, []M{syntheticWorkingPerson("dst@example.test", newYork)})
		slots := workflowRecords(result["slots"])
		if len(slots) != 1 || slots[0]["start"] != tc.start || slots[0]["end"] != tc.end {
			t.Fatal("DST transition used a fixed offset", result)
		}
	}
	result := syntheticWorkingSlots("2026-10-30T20:00:00Z", "2026-10-31T05:00:00Z", []M{syntheticWorkingPerson("night@example.test", syntheticWorkingHours(0, "Friday", 1320, 120))})
	slots := workflowRecords(result["slots"])
	if len(slots) != 1 || slots[0]["start"] != "2026-10-30T22:00:00Z" || slots[0]["end"] != "2026-10-31T02:00:00Z" {
		t.Fatal("configured overnight working period was lost", result)
	}
	transition, ok := calendarTransition(M{"Month": 3, "DayOrder": 5, "DayOfWeek": "Sunday", "Time": "02:00:00"}, 2026, -60)
	if !ok || transition.Format(time.RFC3339) != "2026-03-29T01:00:00Z" {
		t.Fatal("last Sunday rule was interpreted as a nonexistent fifth Sunday", transition)
	}
	southern := M{"bias": -600, "StandardTime": M{"Bias": 0, "Month": 4, "DayOrder": 1, "DayOfWeek": "Sunday", "Time": "03:00:00"}, "DaylightTime": M{"Bias": -60, "Month": 10, "DayOrder": 1, "DayOfWeek": "Sunday", "Time": "02:00:00"}}
	bias, valid := calendarWorkingBias(southern)
	if !valid {
		t.Fatal("southern timezone rejected")
	}
	for _, tc := range []struct{ month, want int }{{1, -660}, {7, -600}} {
		actual, known := bias(time.Date(2026, time.Month(tc.month), 15, 12, 0, 0, 0, time.UTC))
		if !known || actual != tc.want {
			t.Fatal("southern DST season reversed", tc.month, actual)
		}
	}
}

func TestCalendarSlotsExplicitStatusFilters(t *testing.T) {
	people := []M{syntheticWorkingPerson("first@example.test", syntheticWorkingHours(0, "Weekday", 540, 1080)), syntheticWorkingPerson("second@example.test", syntheticWorkingHours(0, "Weekday", 540, 1080))}
	people[0]["intervals"] = []M{{"start": "2026-10-27T10:00:00Z", "end": "2026-10-27T11:00:00Z", "status": "tentative"}, {"start": "2026-10-27T12:00:00Z", "end": "2026-10-27T14:00:00Z", "status": "busy"}, {"start": "2026-10-27T16:00:00Z", "end": "2026-10-27T17:00:00Z", "status": "oof"}, {"start": "2026-10-27T18:00:00Z", "end": "2026-10-27T20:00:00Z", "status": "busy"}}
	people[1]["intervals"] = []M{{"start": "2026-10-27T13:00:00Z", "end": "2026-10-27T15:00:00Z", "status": "tentative"}}
	for _, tc := range []struct {
		filter []string
		want   []string
	}{
		{[]string{"free"}, []string{"free", "free", "free", "free"}},
		{[]string{"busy"}, []string{"busy"}},
		{[]string{"tentative"}, []string{"tentative", "tentative"}},
		{[]string{"free", "tentative"}, []string{"free", "tentative", "free", "tentative", "free", "free"}},
		{[]string{"busy", "tentative"}, []string{"tentative", "busy", "tentative"}},
		{[]string{"free", "busy", "tentative"}, []string{"free", "tentative", "free", "busy", "tentative", "free", "free"}},
	} {
		result := commonCalendarSlots(M{"availability": M{"start": "2026-10-27T09:00:00Z", "end": "2026-10-27T21:00:00Z", "complete": true, "participants": people}, "duration_minutes": 60, "statuses": tc.filter, "allow_tentative": true})
		slots := workflowRecords(result["slots"])
		if len(slots) != len(tc.want) {
			t.Fatal("status union, precedence or working-hours bound is wrong", tc.filter, result)
		}
		for i, slot := range slots {
			if slot["status"] != tc.want[i] {
				t.Fatal("filter changed the actual occupancy label", tc.filter, result)
			}
		}
	}
	var schema M
	for _, tool := range calendarToolComponents() {
		if tool["id"] == "core.calendar.common_slots" {
			schema = obj(tool, "parameters_schema")
		}
	}
	args := M{"availability_id": newID(), "duration_minutes": 60}
	if workflowValidateSchema(schema, args) {
		t.Fatal("new tool calls may omit the explicit filter")
	}
	for _, filter := range [][]string{{}, {"unknown"}, {"free", "tentative"}} {
		args["statuses"] = filter
		valid := workflowValidateSchema(schema, args)
		if valid != (len(filter) == 2) {
			t.Fatal("status filter schema accepts empty or unknown statuses or rejects a union", filter)
		}
	}
}

func TestCalendarSlotsLegacyWorkflowStatusDefaults(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		id := newID()
		person := syntheticWorkingPerson("legacy@example.test", syntheticWorkingHours(0, "Weekday", 540, 1080))
		person["intervals"] = []M{{"start": "2026-10-27T10:00:00Z", "end": "2026-10-27T11:00:00Z", "status": "tentative"}}
		availability := M{"start": "2026-10-27T09:00:00Z", "end": "2026-10-27T12:00:00Z", "complete": true, "participants": []M{person}}
		q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2)`, "calendar-availability:"+id, workflowJSON(availability))
		for _, tentative := range []bool{false, true} {
			env := M{"context": M{}}
			state, _ := q.executeCalendarTool(workflowNode{Type: "core.calendar.common_slots", Parameters: M{"availability_id": id, "duration_minutes": 60, "allow_tentative": tentative}}, env, M{}, M{"mode": "production"})
			result := obj(obj(env, "context"), "tool_result")
			want := 2
			if tentative {
				want = 3
			}
			if state != "COMPLETED" || len(workflowRecords(result["slots"])) != want {
				t.Fatal("legacy saved parameters failed the new explicit-filter contract", result)
			}
		}
	})
}
