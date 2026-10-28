package server

import (
	"fmt"
	"sort"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/domain"
)

func calendarSlotLess(a, b M) bool {
	for _, key := range []string{"free_count", "unknown_count", "busy_count"} {
		x, y := num(a, key), num(b, key)
		if x != y {
			if key == "free_count" {
				return x > y
			}
			return x < y
		}
	}
	return str(a, "start") < str(b, "start")
}

func calendarEventRange(interval M) (time.Time, time.Time, bool) {
	a, ea := calendarTime(str(interval, "start"))
	b, eb := calendarTime(str(interval, "end"))
	return a, b, ea == nil && eb == nil && b.After(a)
}

// Candidate boundaries are exact changes of participant availability, rather
// than a coarse grid. Each mailbox contributes at most one blocker per slot.
func calendarBestDay(availability M, duration time.Duration) (M, []string) {
	people := workflowRecords(availability["participants"])
	start, end := calendarRange(availability)
	windows, unknown := calendarWorkingWindows(people, start, end)
	if len(unknown) > 0 || len(people) == 0 {
		return nil, unknown
	}
	var best M
	for _, window := range windows {
		a, b := calendarRange(window)
		candidates := map[int64]time.Time{}
		add := func(at time.Time) {
			if !at.Before(a) && !at.Add(duration).After(b) {
				candidates[at.UnixNano()] = at
			}
		}
		add(a)
		add(b.Add(-duration))
		for _, person := range people {
			for _, interval := range workflowRecords(person["intervals"]) {
				x, y, ok := calendarEventRange(interval)
				if !ok {
					continue
				}
				add(x)
				add(y)
				add(x.Add(-duration))
				add(y.Add(-duration))
			}
		}
		for _, at := range candidates {
			until := at.Add(duration)
			slot := M{"start": at.UTC().Format(time.RFC3339), "end": until.UTC().Format(time.RFC3339), "free_count": 0, "busy_count": 0, "tentative_count": 0, "unknown_count": 0, "total_participants": len(people), "busy_participants": []M{}}
			blockers := []M{}
			for _, person := range people {
				status := "free"
				severity := 0
				if person["status"] != "available" {
					status, severity = "unknown", 3
				}
				for _, interval := range workflowRecords(person["intervals"]) {
					x, y, ok := calendarEventRange(interval)
					if !ok {
						status, severity = "unknown", 3
						continue
					}
					if !x.Before(until) || !y.After(at) || interval["status"] == "free" {
						continue
					}
					s := str(interval, "status")
					rank := 2
					if s == "tentative" {
						rank = 1
					}
					if s == "unknown" {
						rank = 3
					}
					if rank > severity {
						status, severity = s, rank
					}
				}
				key := "free_count"
				if severity == 1 {
					key = "tentative_count"
				} else if severity == 2 {
					key = "busy_count"
				} else if severity == 3 {
					key = "unknown_count"
				}
				slot[key] = int(num(slot, key)) + 1
				if severity > 0 {
					blockers = append(blockers, M{"email": person["email"], "status": status})
				}
			}
			slot["busy_participants"], slot["fully_free"] = blockers, len(blockers) == 0 && boolean(availability, "complete")
			slot["free_percent"] = 100 * num(slot, "free_count") / float64(len(people))
			if best == nil || calendarSlotLess(slot, best) {
				best = slot
			}
		}
	}
	return best, unknown
}

// One day per durable worker step: no LLM call between days, and cancellation
// or a worker restart cannot lose the cursor or repeat completed days.
func (q *request) calendarFindTime(args, env, step, run M) (string, []int) {
	start, end := calendarRange(args)
	duration := time.Duration(int(num(args, "duration_minutes"))) * time.Minute
	limit := int(num(args, "limit"))
	if limit == 0 {
		limit = 5
	}
	emails := workflowMailAddresses(args["emails"])
	location := q.now().Location()
	if run["mode"] == "simulation" {
		obj(env, "context")["tool_result"] = M{"status": "simulated", "complete": false, "slots": []M{}, "total_participants": len(emails), "timezone": location.String()}
		return "COMPLETED", []int{0}
	}
	op := obj(step, "operation")
	calendar := obj(q.settings(), "calendar")
	sourceID := str(args, "source_id")
	if sourceID == "" && op["kind"] == "calendar_find_time" {
		sourceID = str(op, "source_id")
	}
	source := q.calendarSource(sourceID)
	fingerprint := hash(M{"arguments": args, "timezone": location.String(), "calendar": calendar, "source_id": source["id"]})
	if op["kind"] != "calendar_find_time" || op["fingerprint"] != fingerprint {
		day := start.In(location)
		op = M{"kind": "calendar_find_time", "next_day": day.Format("2006-01-02"), "timezone": location.String(), "slots": []M{}, "checked_days": 0, "skipped_days": 0, "total_candidates": 0, "complete": true, "working_hours_unknown": []string{}}
		op["fingerprint"], op["source_id"] = fingerprint, source["id"]
	}
	day := must(time.ParseInLocation("2006-01-02", str(op, "next_day"), location))
	working := must(domain.WorkingDay(day, str(calendar, "country"), stringsArray(calendar["working_dates"]), stringsArray(calendar["non_working_dates"])))
	a := must(time.ParseInLocation("2006-01-02 15:04", day.Format("2006-01-02")+" "+str(calendar, "workday_start"), location)).UTC()
	b := must(time.ParseInLocation("2006-01-02 15:04", day.Format("2006-01-02")+" "+str(calendar, "workday_end"), location)).UTC()
	if a.Before(start) {
		a = start
	}
	if b.After(end) {
		b = end
	}
	fullyFree := false
	if working && !a.Add(duration).After(b) {
		availability := exchangeAvailability(q.Context, q.calendarConfig(source), emails, a.UTC(), b.UTC())
		op["checked_days"] = int(num(op, "checked_days")) + 1
		if !boolean(availability, "complete") {
			op["complete"] = false
		}
		best, unknown := calendarBestDay(availability, duration)
		if len(unknown) > 0 {
			op["complete"] = false
			seen := map[string]bool{}
			all := stringsArray(op["working_hours_unknown"])
			for _, email := range all {
				seen[email] = true
			}
			for _, email := range unknown {
				if !seen[email] {
					seen[email] = true
					all = append(all, email)
				}
			}
			op["working_hours_unknown"] = all
		}
		if best != nil {
			if num(best, "unknown_count") > 0 {
				op["complete"] = false
			}
			fullyFree = boolean(best, "fully_free")
			slots := append(workflowRecords(op["slots"]), best)
			sort.SliceStable(slots, func(i, j int) bool { return calendarSlotLess(slots[i], slots[j]) })
			op["total_candidates"] = int(num(op, "total_candidates")) + 1
			if len(slots) > limit {
				slots = slots[:limit]
			}
			op["slots"] = slots
		}
	} else {
		op["skipped_days"] = int(num(op, "skipped_days")) + 1
	}
	next := day.AddDate(0, 0, 1)
	op["checked_through"], op["next_day"] = day.Format("2006-01-02"), next.Format("2006-01-02")
	op["progress"] = q.contactText(fmt.Sprintf("Проверено рабочих дней: %d; участников: %d; проверен день %s", int(num(op, "checked_days")), len(emails), day.Format("02.01.2006")), fmt.Sprintf("Working days checked: %d; participants: %d; last day: %s", int(num(op, "checked_days")), len(emails), day.Format("2006-01-02")), fmt.Sprintf("已检查工作日：%d；参与者：%d；日期：%s", int(num(op, "checked_days")), len(emails), day.Format("2006-01-02")))
	op["retry_base"] = step["attempts"]
	q.wfExec(`UPDATE wf_steps SET operation=$2,next_at=now()+interval '1 second' WHERE id=$1`, step["id"], workflowJSON(op))
	if !fullyFree && next.UTC().Before(end) {
		return "WAITING_TIME", []int{}
	}
	status := "found"
	if len(workflowRecords(op["slots"])) == 0 {
		status = "no_slots"
	}
	if !boolean(op, "complete") {
		status = "partial"
	}
	result := pick(op, "slots", "checked_days", "skipped_days", "total_candidates", "checked_through", "complete", "working_hours_unknown")
	result["status"], result["fully_free_found"], result["stopped_early"] = status, fullyFree, fullyFree && next.UTC().Before(end)
	result["total_participants"], result["timezone"], result["truncated"], result["checked_at"] = len(emails), location.String(), num(op, "total_candidates") > float64(len(workflowRecords(op["slots"]))), q.now().Format(time.RFC3339)
	obj(env, "context")["tool_result"] = result
	return "COMPLETED", []int{0}
}
