package server

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCalendarBestDayUsesExactBoundariesAndReportsBlockers(t *testing.T) {
	people := []M{syntheticWorkingPerson("first@example.test", syntheticWorkingHours(0, "Weekday", 540, 1080)), syntheticWorkingPerson("second@example.test", syntheticWorkingHours(0, "Weekday", 540, 1080))}
	people[0]["intervals"] = []M{{"start": "2026-11-05T09:00:00Z", "end": "2026-11-05T10:07:00Z", "status": "busy"}}
	people[1]["intervals"] = []M{{"start": "2026-11-05T10:37:00Z", "end": "2026-11-05T12:00:00Z", "status": "tentative"}}
	availability := M{"start": "2026-11-05T09:00:00Z", "end": "2026-11-05T12:00:00Z", "complete": true, "participants": people}
	best, unknown := calendarBestDay(availability, 30*time.Minute)
	if len(unknown) != 0 || best["start"] != "2026-11-05T10:07:00Z" || best["fully_free"] != true || num(best, "free_count") != 2 {
		t.Fatal("exact optimal boundary was missed", best, unknown)
	}
	people[0]["status"] = "unknown"
	availability["complete"] = false
	best, _ = calendarBestDay(availability, 30*time.Minute)
	if best["fully_free"] != false || num(best, "unknown_count") != 1 || len(workflowRecords(best["busy_participants"])) != 1 {
		t.Fatal("unknown calendar was treated as free", best)
	}
	people[0]["status"] = "available"
	people[0]["intervals"] = []M{{"start": "2026-10-01T00:00:00Z", "end": "2026-12-01T00:00:00Z", "status": "oof"}}
	best, _ = calendarBestDay(availability, 30*time.Minute)
	if best["fully_free"] != false || workflowRecords(best["busy_participants"])[0]["status"] != "oof" {
		t.Fatal("long absence was ignored", best)
	}
}

func TestCalendarFindTimeRanksFiftyPeopleAndResumesWithoutRawCalendars(t *testing.T) {
	for _, fullyFreeLater := range []bool{true, false} {
		t.Run(fmt.Sprint(fullyFreeLater), func(t *testing.T) {
			s := testServer(t)
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}, "calendar": M{"workday_start": "09:00", "workday_end": "18:00"}}}, 200)
			var reads atomic.Int64
			emails := []string{}
			for i := 0; i < 50; i++ {
				emails = append(emails, fmt.Sprintf("participant%02d@example.test", i))
			}
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := string(must(io.ReadAll(r.Body)))
				if !strings.Contains(body, "GetUserAvailabilityRequest") {
					t.Error("non-read calendar operation")
					return
				}
				day := reads.Add(1)
				if day > 2 {
					t.Error("search did not stop when fully free")
				}
				if strings.Count(body, "<t:MailboxData>") != 50 {
					t.Error("not all participants were queried")
				}
				date := "2026-11-05"
				if day == 2 {
					date = "2026-11-06"
				}
				if !strings.Contains(body, date+"T06:00:00") {
					t.Error("daily work window lost Moscow timezone")
				}
				rule := `<Bias>0</Bias><Time>00:00:00</Time><DayOrder>0</DayOrder><Month>0</Month><DayOfWeek>Sunday</DayOfWeek>`
				hours := `<WorkingHours><TimeZone><Bias>-180</Bias><StandardTime>` + rule + `</StandardTime><DaylightTime>` + rule + `</DaylightTime></TimeZone><WorkingPeriodArray><WorkingPeriod><DayOfWeek>Weekday</DayOfWeek><StartTimeInMinutes>540</StartTimeInMinutes><EndTimeInMinutes>1080</EndTimeInMinutes></WorkingPeriod></WorkingPeriodArray></WorkingHours>`
				fmt.Fprint(w, "<Response>")
				for i := 0; i < 50; i++ {
					event := ""
					if (day == 1 || !fullyFreeLater) && i < 2 {
						kind := "Busy"
						if i == 1 {
							kind = "Tentative"
						}
						event = `<CalendarEventArray><CalendarEvent><StartTime>` + date + `T06:00:00</StartTime><EndTime>` + date + `T15:00:00</EndTime><BusyType>` + kind + `</BusyType></CalendarEvent></CalendarEventArray>`
					}
					fmt.Fprint(w, `<FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType>`+event+hours+`</FreeBusyView></FreeBusyResponse>`)
				}
				fmt.Fprint(w, "</Response>")
			}))
			defer remote.Close()
			policyJob(t, s, func(q *request) {
				q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
			})
			graph := workflowLinear([]string{"core.trigger", "core.calendar.find_time", "core.finish"})
			end := "2026-11-09T18:00:00+03:00"
			limit := 5
			if !fullyFreeLater {
				end = "2026-11-06T18:00:00+03:00"
				limit = 1
			}
			graph.Nodes[1].Parameters = M{"emails": emails, "source_id": "synthetic_calendar", "start": "2026-11-05T09:00:00+03:00", "end": end, "duration_minutes": 30, "limit": limit}
			id := startStandaloneToolRun(t, s, graph)
			for i := 0; reads.Load() < 1 && i < 8; i++ {
				pumpToolWorkflow(t, s, 1)
			}
			if reads.Load() != 1 {
				t.Fatal("first day not persisted", reads.Load())
			}
			restarted := New(s.Pool, s.Config, s.Version)
			pumpToolWorkflow(t, restarted, 20)
			run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+id, nil, 200).(map[string]any))
			result := obj(obj(obj(run, "output"), "context"), "tool_result")
			slots := workflowRecords(result["slots"])
			if run["state"] != "COMPLETED" || reads.Load() != 2 || num(result, "checked_days") != 2 || num(result, "total_participants") != 50 || result["fully_free_found"] != fullyFreeLater || len(slots) == 0 {
				t.Fatal("durable daily search failed", run["state"], result, reads.Load())
			}
			blocked := slots[0]
			if fullyFreeLater {
				if len(slots) != 2 || num(slots[0], "free_count") != 50 || result["stopped_early"] != true {
					t.Fatal("fully-free day was not ranked first or search continued", result)
				}
				blocked = slots[1]
			} else if len(slots) != 1 || result["truncated"] != true {
				t.Fatal("result limit ignored", result)
			}
			if num(blocked, "free_count") != 48 || num(blocked, "busy_count") != 1 || num(blocked, "tentative_count") != 1 || len(workflowRecords(blocked["busy_participants"])) != 2 {
				t.Fatal("busy participant list or rank is wrong", blocked)
			}
			blockers := workflowRecords(blocked["busy_participants"])
			if blockers[0]["email"] != emails[0] || blockers[0]["status"] != "busy" || blockers[1]["email"] != emails[1] || blockers[1]["status"] != "tentative" {
				t.Fatal("wrong participants listed as busy", blockers)
			}
			if strings.Contains(string(workflowJSON(result)), `"intervals"`) || len(workflowJSON(result)) > 8000 {
				t.Fatal("raw calendar grids leaked into the LLM result")
			}
		})
	}
}
