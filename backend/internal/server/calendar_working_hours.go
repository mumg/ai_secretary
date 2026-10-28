package server

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func calendarHourInt(m M, key string) (int, bool) {
	v, err := strconv.Atoi(fmt.Sprint(m[key]))
	return v, err == nil
}

func calendarWeekdays(value string) (map[time.Weekday]bool, bool) {
	days := map[time.Weekday]bool{}
	for _, word := range strings.Fields(value) {
		found := false
		for day := time.Sunday; day <= time.Saturday; day++ {
			if word == day.String() || word == "Day" || word == "Weekday" && day != time.Sunday && day != time.Saturday || word == "WeekendDay" && (day == time.Sunday || day == time.Saturday) {
				days[day], found = true, true
			}
		}
		if !found {
			return nil, false
		}
	}
	return days, len(days) > 0
}

// EWS uses UTC = local time + Bias + StandardTime/DaylightTime.Bias.
// Transition times are local wall times in the offset in force before the change.
// https://learn.microsoft.com/en-us/exchange/client-developer/web-service-reference/timezone-availability
func calendarTransition(rule M, year, priorBias int) (time.Time, bool) {
	month, mok := calendarHourInt(rule, "Month")
	order, ook := calendarHourInt(rule, "DayOrder")
	clock, err := time.Parse("15:04:05", str(rule, "Time"))
	days, dok := calendarWeekdays(str(rule, "DayOfWeek"))
	if !mok || month < 1 || month > 12 || !ook || order < 1 || order > 5 || err != nil || clock.Second() != 0 || !dok {
		return time.Time{}, false
	}
	if value := str(rule, "Year"); value != "" && value != "0" && value != strconv.Itoa(year) {
		return time.Time{}, false
	}
	matches := []time.Time{}
	for day := 1; day <= 31; day++ {
		date := time.Date(year, time.Month(month), day, clock.Hour(), clock.Minute(), clock.Second(), 0, time.UTC)
		if int(date.Month()) != month {
			break
		}
		if days[date.Weekday()] {
			matches = append(matches, date)
		}
	}
	if order == 5 {
		order = len(matches) // EWS fifth means the last occurrence in the month.
	}
	if order > len(matches) {
		return time.Time{}, false
	}
	return matches[order-1].Add(time.Duration(priorBias) * time.Minute), true
}

func calendarWorkingBias(zone M) (func(time.Time) (int, bool), bool) {
	base, ok := calendarHourInt(zone, "bias")
	if !ok || base < -1440 || base > 1440 {
		return nil, false
	}
	standard, daylight := obj(zone, "StandardTime"), obj(zone, "DaylightTime")
	stdBias, stdOK := calendarHourInt(standard, "Bias")
	dayBias, dayOK := calendarHourInt(daylight, "Bias")
	stdMonth, smOK := calendarHourInt(standard, "Month")
	dayMonth, dmOK := calendarHourInt(daylight, "Month")
	if !stdOK || !dayOK || !smOK || !dmOK || base+stdBias < -1440 || base+stdBias > 1440 || base+dayBias < -1440 || base+dayBias > 1440 {
		return nil, false
	}
	if stdMonth == 0 && dayMonth == 0 {
		return func(time.Time) (int, bool) { return base + stdBias, true }, true
	}
	type transitions struct {
		standard, daylight time.Time
		valid              bool
	}
	cache := map[int]transitions{}
	return func(at time.Time) (int, bool) {
		year := at.Add(-time.Duration(base+stdBias) * time.Minute).Year()
		change, exists := cache[year]
		if !exists {
			std, a := calendarTransition(standard, year, base+dayBias)
			day, b := calendarTransition(daylight, year, base+stdBias)
			change = transitions{std, day, a && b && !std.Equal(day)}
			cache[year] = change
		}
		if !change.valid {
			return 0, false
		}
		isDaylight := !at.Before(change.daylight) && at.Before(change.standard)
		if change.standard.Before(change.daylight) {
			isDaylight = at.Before(change.standard) || !at.Before(change.daylight)
		}
		if isDaylight {
			return base + dayBias, true
		}
		return base + stdBias, true
	}, true
}

func calendarWorkingPredicate(hours M) (func(time.Time) (bool, bool), bool) {
	bias, ok := calendarWorkingBias(obj(hours, "timezone"))
	if !ok {
		return nil, false
	}
	type period struct {
		days       map[time.Weekday]bool
		start, end int
	}
	periods := []period{}
	for _, value := range workflowRecords(hours["periods"]) {
		days, d := calendarWeekdays(str(value, "days"))
		start, a := calendarHourInt(value, "start_minutes")
		end, b := calendarHourInt(value, "end_minutes")
		if !d || !a || !b || start < 0 || start >= 1440 || end < 0 || end > 1440 || start == end {
			return nil, false
		}
		periods = append(periods, period{days, start, end})
	}
	if len(periods) == 0 {
		return nil, false
	}
	return func(at time.Time) (bool, bool) {
		offset, known := bias(at)
		if !known {
			return false, false
		}
		local := at.Add(-time.Duration(offset) * time.Minute)
		minute, day := local.Hour()*60+local.Minute(), local.Weekday()
		for _, p := range periods {
			if p.start < p.end && p.days[day] && minute >= p.start && minute < p.end || p.start > p.end && (p.days[day] && minute >= p.start || p.days[(day+6)%7] && minute < p.end) {
				return true, true
			}
		}
		return false, true
	}, true
}

// Working periods have minute precision. Scan UTC minutes to preserve both sides
// of DST transitions, then intersect with exact caller and availability bounds.
func calendarWorkingWindows(people []M, start, end time.Time) ([]M, []string) {
	predicates := []func(time.Time) (bool, bool){}
	unknown := []string{}
	for _, person := range people {
		predicate, ok := calendarWorkingPredicate(obj(person, "working_hours"))
		if !ok {
			unknown = append(unknown, str(person, "email"))
		}
		predicates = append(predicates, predicate)
	}
	if len(unknown) > 0 {
		return nil, unknown
	}
	windows := []M{}
	var opened time.Time
	for at := start.Truncate(time.Minute); at.Before(end); at = at.Add(time.Minute) {
		working := true
		for i, predicate := range predicates {
			allowed, known := predicate(at)
			if !known {
				return nil, []string{str(people[i], "email")}
			}
			working = working && allowed
		}
		if working && opened.IsZero() {
			opened = at
			if opened.Before(start) {
				opened = start
			}
		}
		if !working && !opened.IsZero() {
			windows = append(windows, M{"start": opened.Format(time.RFC3339), "end": at.Format(time.RFC3339)})
			opened = time.Time{}
		}
	}
	if !opened.IsZero() {
		windows = append(windows, M{"start": opened.Format(time.RFC3339), "end": end.Format(time.RFC3339)})
	}
	return windows, unknown
}
