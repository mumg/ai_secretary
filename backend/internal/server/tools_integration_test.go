package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/exchangeclient"
)

func TestReviewChoicePersistsValidatedValuesAndResumes(t *testing.T) {
	s := testServer(t)
	task := M(call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic selection"}, 201).(map[string]any))
	g := workflowLinear([]string{"core.trigger", "core.review", "core.set", "core.finish"})
	g.Nodes[1].Parameters = M{"title": "Select a synthetic calendar", "answer_mode": "single", "options": []M{{"id": "first", "label": "Synthetic primary", "value": M{"calendar_id": "calendar-a"}}, {"id": "second", "label": "Synthetic alternate", "value": M{"calendar_id": "calendar-b"}}}}
	g.Nodes[2].Parameters = M{"values": M{"context.selected": "=context.review_answer.values"}}
	id := workflowTestDefinition(t, s, g)
	r := M(call(t, s, "POST", "/api/v1/admin/workflows/"+id+"/simulate", M{"object_type": "task", "object_id": task["id"]}, 202).(map[string]any))
	s.drainWorkflow(context.Background(), str(r, "id"))
	run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any))
	review := workflowRecords(run["reviews"])[0]
	path := "/api/v1/review/" + str(review, "id")
	card := M(call(t, s, "GET", path, nil, 200).(map[string]any))
	if obj(card, "choice")["mode"] != "single" {
		t.Fatal("choice missing")
	}
	call(t, s, "POST", path+"/decision", M{"status": "APPROVED", "revision": 1, "selected_ids": []string{"forged"}}, 422)
	call(t, s, "POST", path+"/decision", M{"status": "APPROVED", "revision": 1, "selected_ids": []string{"first", "second"}}, 422)
	body := M{"status": "APPROVED", "revision": 1, "selected_ids": []string{"second"}, "text": ""}
	decision := M(call(t, s, "POST", path+"/decision", body, 200).(map[string]any))
	values := workflowRecords(obj(decision, "answer")["values"])
	if len(values) != 1 || values[0]["calendar_id"] != "calendar-b" {
		t.Fatal("client supplied values accepted", values)
	}
	call(t, s, "POST", path+"/decision", body, 200)
	call(t, s, "POST", path+"/decision", M{"status": "APPROVED", "revision": 1, "selected_ids": []string{"first"}}, 409)
	restarted := New(s.Pool, s.Config, s.Version)
	restarted.drainWorkflow(context.Background(), str(r, "id"))
	run = M(call(t, restarted, "GET", "/api/v1/admin/workflow-runs/"+str(r, "id"), nil, 200).(map[string]any))
	if run["state"] != "COMPLETED" || workflowRecords(obj(obj(run, "output"), "context")["selected"])[0]["calendar_id"] != "calendar-b" {
		t.Fatal("choice continuation lost", run["state"])
	}
}

func pumpToolWorkflow(t *testing.T, s *Server, count int) {
	t.Helper()
	for i := 0; i < count; i++ {
		policySQL(t, s, `UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')`)
		if !s.processWorkflowStep(context.Background(), "") {
			break
		}
	}
}
func TestChatCalendarAvailabilityUsesToolsWithoutInvitations(t *testing.T) {
	s := testServer(t)
	var availabilityCalls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		switch {
		case strings.Contains(body, "GetUserAvailabilityRequest"):
			availabilityCalls.Add(1)
			for _, email := range []string{"owner@example.test", "first@example.test", "second@example.test"} {
				if !strings.Contains(body, email) {
					t.Error("participant missing from availability request")
				}
			}
			fmt.Fprint(w, `<Response>`)
			for i := 0; i < 3; i++ {
				fmt.Fprint(w, `<FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType>`+calendarUTCWorkingHoursXML+`</FreeBusyView></FreeBusyResponse>`)
			}
			fmt.Fprint(w, `</Response>`)
		case strings.Contains(body, "GetFolder"), strings.Contains(body, "FindFolder"):
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><RootFolder IncludesLastItemInRange="true"><CalendarFolder><FolderId Id="synthetic-calendar"/><DisplayName>Synthetic calendar</DisplayName><EffectiveRights><Read>true</Read></EffectiveRights></CalendarFolder></RootFolder></Response>`)
		default:
			t.Error("availability request must not create events or send invitations")
			w.WriteHeader(400)
		}
	}))
	defer remote.Close()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
	})
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			if !strings.Contains(string(workflowJSON(input["tool_catalog"])), "core.calendar.availability") {
				t.Error("router cannot discover calendar access")
			}
			return M{"category": "tools"}
		}
		identity := obj(input, "user_identity")
		if len(stringsArray(identity["addresses"])) != 1 || stringsArray(identity["addresses"])[0] != "owner@example.test" {
			t.Error("model cannot identify the owner from configured identity")
		}
		observations := workflowRecords(input["observations"])
		switch len(observations) {
		case 0:
			return M{"action": "call", "tool_id": "core.calendar.list", "arguments": M{}}
		case 1:
			calendars := workflowRecords(obj(observations[0], "result")["items"])
			if len(calendars) != 1 {
				t.Fatal("calendar discovery failed")
			}
			return M{"action": "call", "tool_id": "core.calendar.availability", "arguments": M{"emails": []string{stringsArray(identity["addresses"])[0], "first@example.test", "second@example.test"}, "start": "2026-01-02T09:00:00Z", "end": "2026-01-02T10:00:00Z"}}
		case 2:
			return M{"action": "call", "tool_id": "core.calendar.common_slots", "arguments": M{"availability_id": obj(observations[1], "result")["availability_id"], "duration_minutes": 30, "statuses": []string{"free"}}}
		default:
			slots := workflowRecords(obj(observations[2], "result")["slots"])
			if len(slots) == 0 {
				t.Fatal("no grounded common slot returned")
			}
			return M{"action": "answer", "answer": "Общее свободное окно найдено по календарям."}
		}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подбери время, когда свободны я, first@example.test и second@example.test, на 30 минут 2 января с 09:00 до 10:00 UTC."}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 40)
	result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if availabilityCalls.Load() != 1 || result["status"] != "COMPLETED" || !strings.Contains(str(result, "answer"), "по календарям") {
		t.Fatal("chat did not use connected calendar tools", result["status"], result["error"], "availability calls", availabilityCalls.Load(), "answer", result["answer"])
	}
}
func TestChatToolsChoosesReviewThenResumesWithoutSavedWorkflow(t *testing.T) {
	s := testServer(t)
	var calls atomic.Int64
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		calls.Add(1)
		observations := workflowRecords(input["observations"])
		if len(observations) == 0 {
			return M{"action": "call", "tool_id": "core.review", "arguments": M{"title": "Choose a synthetic option", "answer_mode": "single", "options": []M{{"id": "a", "label": "Synthetic A", "value": "selected-a"}, {"id": "b", "label": "Synthetic B", "value": "selected-b"}}}}
		}
		result := obj(observations[0], "result")
		if stringsArray(result["values"])[0] != "selected-b" {
			t.Error("model did not receive the selected value")
		}
		return M{"action": "answer", "answer": "Выбран второй вариант."}
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Ask me to choose a synthetic option"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 8)
	var review M
	policyJob(t, s, func(q *request) {
		review = q.wfOne(`SELECT * FROM wf_reviews WHERE state='PENDING'`)
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_definitions WHERE NOT builtin`), "n") != 0 {
			t.Error("individual tool execution saved a process")
		}
	})
	before := calls.Load()
	pumpToolWorkflow(t, s, 5)
	if calls.Load() != before {
		t.Fatal("waiting for review consumed LLM")
	}
	call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"], "selected_ids": []string{"b"}}, 200)
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 12)
	result := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if result["status"] != "COMPLETED" || !strings.Contains(str(result, "answer"), "второй") {
		t.Fatal("chat did not continue", result["status"], result["error"])
	}
}
func TestCloseCirclePrefersKnownHomonymButPreservesExplicitAddress(t *testing.T) {
	s := testServer(t)
	a := M(call(t, s, "POST", "/api/v1/persons", M{"name": "Тестимир Примеров", "email": "close@example.test"}, 200).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/persons", M{"name": "Тестимир Примеров", "email": "other@example.test"}, 200).(map[string]any))
	call(t, s, "PUT", "/api/v1/persons/"+str(a, "id")+"/close-circle", M{"pinned": true}, 200)
	result := M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Тестимир Примеров"}}, 200).(map[string]any))
	if obj(result, "person")["id"] != a["id"] || result["basis"] != "close_circle" {
		t.Fatal("close circle ignored", result)
	}
	result = M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Тестимир Примеров", "email": "other@example.test"}}, 200).(map[string]any))
	if obj(result, "person")["id"] != b["id"] {
		t.Fatal("explicit email replaced")
	}
	call(t, s, "PUT", "/api/v1/persons/"+str(b, "id")+"/close-circle", M{"pinned": true}, 200)
	result = M(call(t, s, "POST", "/api/v1/persons/resolve", M{"person": M{"name": "Тестимир Примеров"}}, 200).(map[string]any))
	if result["status"] != "ambiguous" {
		t.Fatal("equal close contacts silently selected")
	}
	book := M(call(t, s, "GET", "/api/v1/address-book/search?q=Тестимир", nil, 200).(map[string]any))
	if !addressBookContacts(book)[0].CloseCircle {
		t.Fatal("LLM lookup lacks close circle metadata")
	}
}
func TestExchangeAvailabilityPartialUnknownAndDeterministicSlots(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), "Detailed") || !strings.Contains(string(raw), "<t:Bias>0</t:Bias>") {
			t.Error("availability request exposes event details or misses UTC")
		}
		fmt.Fprint(w, `<Response><FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType><CalendarEventArray><CalendarEvent><StartTime>2026-01-02T09:30:00</StartTime><EndTime>2026-01-02T10:00:00</EndTime><BusyType>Tentative</BusyType></CalendarEvent></CalendarEventArray>`+calendarUTCWorkingHoursXML+`</FreeBusyView></FreeBusyResponse><FreeBusyResponse><ResponseCode>ErrorMailRecipientNotFound</ResponseCode></FreeBusyResponse></Response>`)
	}))
	defer remote.Close()
	start := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Hour)
	result := exchangeAvailability(context.Background(), exchangeclient.Config{URL: remote.URL}, []string{"first@example.test", "missing@example.test"}, start, end)
	if boolean(result, "complete") || workflowRecords(result["participants"])[1]["status"] != "unknown" {
		t.Fatal("missing calendar treated free", result)
	}
	slots := commonCalendarSlots(M{"availability": result, "duration_minutes": 30})
	if len(workflowRecords(slots["slots"])) != 0 {
		t.Fatal("unknown participant ignored")
	}
	result["complete"] = true
	result["participants"] = workflowRecords(result["participants"])[:1]
	slots = commonCalendarSlots(M{"availability": result, "duration_minutes": 30})
	windows := workflowRecords(slots["slots"])
	if len(windows) != 2 || windows[0]["end"] != "2026-01-02T09:30:00Z" || windows[1]["start"] != "2026-01-02T10:00:00Z" {
		t.Fatal("tentative not excluded", slots)
	}
	slots = commonCalendarSlots(M{"availability": result, "duration_minutes": 30, "allow_tentative": true})
	windows = workflowRecords(slots["slots"])
	if len(windows) != 3 || windows[1]["status"] != "tentative" {
		t.Fatal("tentative not distinguished", slots)
	}
}
func TestToolCatalogPluginContractAndOutputValidation(t *testing.T) {
	tool := pluginTool{ID: "synthetic_lookup", Name: "Synthetic lookup", Instructions: "Read a synthetic record", Version: 1, InputSchema: toolObject(M{"key": M{"type": "string"}}, "key"), OutputSchema: toolObject(M{"value": M{"type": "string"}, "starts_at": M{"type": "string", "format": "date-time"}}, "value"), Idempotent: true}
	if validPluginTools([]pluginTool{tool}, nil, map[string]bool{}, nil) {
		t.Fatal("tool accepted without execute permission")
	}
	if !validPluginTools([]pluginTool{tool}, nil, map[string]bool{pluginWorkflowExecute: true}, nil) {
		t.Fatal("valid tool rejected")
	}
	s := testServer(t)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"server": M{"timezone": "Europe/Moscow"}}}, 200)
	plugin := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_tools", "label": "Synthetic tools", "permissions": []string{pluginWorkflowExecute}}, 201).(map[string]any))
	policySQL(t, s, `UPDATE plugin_installations SET package_manifest=$1,package_sha256=$2 WHERE id='synthetic_tools'`, workflowJSON(M{"tools": []pluginTool{tool}}), strings.Repeat("b", 64))
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/enable", M{}, 200)
	catalog := M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))
	found := false
	for _, c := range workflowRecords(catalog["items"]) {
		if c["id"] == "synthetic_tools:synthetic_lookup" {
			found = true
		}
	}
	if !found {
		t.Fatal("plugin tool not published")
	}
	g := workflowLinear([]string{"core.trigger", "synthetic_tools:synthetic_lookup", "core.finish"})
	g.Nodes[1].Parameters = M{"key": "synthetic-key"}
	runID := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	invoke := func(action string, b M, status int) M {
		return signedPluginPathCall(t, s, "synthetic_tools", str(plugin, "secret"), "tool_nonce_"+strings.ReplaceAll(newID(), "-", ""), "workflow:component-"+action, b, status)
	}
	step := obj(invoke("claim", M{}, 200), "step")
	if step["component"] != "synthetic_tools:synthetic_lookup" {
		t.Fatal("tool not executable through workflow", step)
	}
	if obj(step, "input")["timezone"] != "Europe/Moscow" {
		t.Error("plugin did not receive the configured timezone")
	}
	out := workflowClone(obj(step, "input"))
	obj(out, "context")["tool_result"] = M{"value": 3}
	body := M{"step_id": step["id"], "lease_token": step["lease_token"], "output": out}
	invoke("complete", body, 422)
	obj(out, "context")["tool_result"] = M{"value": "synthetic-result"}
	obj(obj(out, "context"), "tool_result")["starts_at"] = "2026-11-05T12:30:00Z"
	invoke("complete", body, 200)
	invoke("complete", body, 200)
	s.drainWorkflow(context.Background(), runID)
	run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any))
	if run["state"] != "COMPLETED" {
		t.Fatal("tool result not resumed")
	}
	if obj(obj(obj(run, "output"), "context"), "tool_result")["starts_at"] != "2026-11-05T15:30:00+03:00" {
		t.Fatal("plugin result bypassed central timezone conversion", run["output"])
	}
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/disable", M{}, 200)
	catalog = M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))
	for _, c := range workflowRecords(catalog["items"]) {
		if c["id"] == "synthetic_tools:synthetic_lookup" {
			t.Fatal("disabled source remained in catalog")
		}
	}

}

func startStandaloneToolRun(t *testing.T, s *Server, g workflowGraph) string {
	t.Helper()
	var id string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		def := q.workflowDefinition("builtin.chat")
		env := M{"date": time.Now().Format(time.RFC3339), "source": M{"kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Synthetic tool request", "original": M{}, "context": M{}}
		q.validateWorkflow(g)
		run := q.workflowStart(def, g, g.Nodes[0].ID, env, newID(), "live", "chat", newID(), "", nil)
		id = str(run, "id")
	})
	return id
}
func TestSavedToolWorkflowStaysManualAndReusesArguments(t *testing.T) {
	s := testServer(t)
	function := workflowLinear([]string{"core.trigger", "core.set", "core.finish"})
	function.Nodes[0].Parameters = M{"object_type": "chat"}
	function.Nodes[1].Parameters = M{"values": M{"context.result": "=original.input"}}
	save := workflowLinear([]string{"core.trigger", "core.workflow.save", "core.finish"})
	save.Nodes[1].Parameters = M{"name": "Synthetic reusable function", "description": "Returns a supplied input", "input_schema": toolObject(M{"input": M{"type": "string"}}, "input"), "graph": workflowMap(function)}
	runID := startStandaloneToolRun(t, s, save)
	s.drainWorkflow(context.Background(), runID)
	var toolID string
	policyJob(t, s, func(q *request) {
		d := q.wfOne(`SELECT * FROM wf_definitions WHERE callable`)
		if boolean(d, "enabled") {
			t.Error("saving function enabled automatic triggers")
		}
		toolID = "function:" + str(d, "id")
	})
	g := workflowLinear([]string{"core.trigger", toolID, "core.finish"})
	g.Nodes[1].Parameters = M{"input": "synthetic-value"}
	runID = startStandaloneToolRun(t, s, g)
	pumpToolWorkflow(t, s, 20)
	run := M(call(t, s, "GET", "/api/v1/admin/workflow-runs/"+runID, nil, 200).(map[string]any))
	if run["state"] != "COMPLETED" || obj(obj(obj(run, "output"), "context"), "tool_result")["result"] != "synthetic-value" {
		t.Fatal("saved function did not return result", run["state"])
	}
}
func TestCalendarDispatchLostResponseCannotDuplicate(t *testing.T) {
	s := testServer(t)
	var writes atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		switch {
		case strings.Contains(body, "GetUserAvailabilityRequest"):
			fmt.Fprint(w, `<Response><FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse><FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse></Response>`)
		case strings.Contains(body, "FindFolder"):
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><RootFolder IncludesLastItemInRange="true"><CalendarFolder><FolderId Id="synthetic-calendar"/><DisplayName>Synthetic calendar</DisplayName><EffectiveRights><CreateContents>true</CreateContents><Read>true</Read></EffectiveRights></CalendarFolder></RootFolder></Response>`)
		case strings.Contains(body, "GetFolder"):
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarFolder><FolderId Id="synthetic-calendar"/><EffectiveRights><CreateContents>true</CreateContents></EffectiveRights></CalendarFolder></Response>`)
		case strings.Contains(body, "CreateItem"):
			writes.Add(1)
			if !strings.Contains(body, `SendMeetingInvitations="SendToAllAndSaveCopy"`) {
				t.Error("not a calendar invitation")
			}
			w.WriteHeader(503)
		default:
			t.Error("unexpected EWS operation")
		}
	}))
	defer remote.Close()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
	})
	graph := workflowLinear([]string{"core.trigger", "core.calendar.event_create", "core.finish"})
	graph.Nodes[1].Parameters = M{"subject": "Synthetic meeting", "attendees": []string{"participant@example.test"}, "start": "2026-01-02T09:00:00Z", "end": "2026-01-02T10:00:00Z", "send_invitations": true}
	runID := startStandaloneToolRun(t, s, graph)
	s.drainWorkflow(context.Background(), runID)
	s.dispatchWorkflowCalendar(context.Background())
	s.dispatchWorkflowCalendar(context.Background())
	policyJob(t, s, func(q *request) {
		step := q.wfOne(`SELECT * FROM wf_steps WHERE run_id=$1 AND node_id='step-1'`, runID)
		if step["state"] != "WAITING_EFFECT" {
			t.Error("uncertain create was not retained", step["state"])
		}
	})
	if writes.Load() != 1 {
		t.Fatal("calendar creation repeated", writes.Load())
	}
}

func TestCloseCircleCountsInteractionDaysNotDirectoryImports(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_circle", "label": "Synthetic correspondence", "source_type": "exchange", "enabled": true})
		q.observeDirectoryPerson("synthetic_circle", M{"name": "Тестимир Примеров", "email": "regular@example.test"})
		q.observeDirectoryPerson("synthetic_circle", M{"name": "Тестимир Примеров", "email": "imported@example.test"})
		for i := 0; i < 3; i++ {
			e := q.createEvent(M{"source_id": "synthetic_circle", "source_type": "exchange", "external_id": fmt.Sprintf("synthetic-%d", i), "event_type": "email", "author": "Тестимир Примеров <regular@example.test>", "body": "Synthetic correspondence", "content_hash": fmt.Sprintf("synthetic-%d", i), "occurred_at": time.Now().Add(-time.Duration(i+1) * 24 * time.Hour)})
			q.observeDirectoryEvent(e)
			q.observeDirectoryEvent(e)
		}
		resolved := q.resolveLocalDirectoryPerson("", M{"name": "Тестимир Примеров"})
		if resolved["basis"] != "close_circle" || obj(resolved, "person")["primary_email"] != "regular@example.test" {
			t.Error("interaction history not preferred", resolved)
		}
		if num(q.one(`SELECT count(*) AS n FROM person_communications`), "n") != 3 {
			t.Error("reimport inflated interaction counts")
		}
	})
}
func TestToolGroundingRejectsInventedAndEchoedEmail(t *testing.T) {
	original := M{"query": "Find a synthetic participant", "history": []M{{"role": "assistant", "content": "invented@example.test"}}}
	if toolEmailGrounded("invented@example.test", original, nil) {
		t.Fatal("assistant text authorized invented email")
	}
	if toolEmailGrounded("invented@example.test", original, []M{{"status": "invalid_call", "arguments": M{"email": "invented@example.test"}}}) {
		t.Fatal("rejected argument became evidence")
	}
	if !toolEmailGrounded("real@example.test", original, []M{{"status": "COMPLETED", "tool_id": "core.address_book.search", "result": M{"items": []M{{"email": "real@example.test"}}}}}) {
		t.Fatal("real provider result not usable")
	}
}

func TestToolSchemasCompileIncludingNoArgumentTools(t *testing.T) {
	for _, c := range workflowBuiltinComponents() {
		if !boolean(c, "tool") {
			continue
		}
		if _, err := workflowCompileSchema(obj(c, "parameters_schema")); err != nil {
			t.Errorf("invalid tool input schema %s: %v", c["id"], err)
		}
		if _, err := workflowCompileSchema(obj(c, "output_schema")); err != nil {
			t.Errorf("invalid tool result schema %s: %v", c["id"], err)
		}
	}
	if !workflowValidateSchema(obj(calendarToolComponents()[0], "parameters_schema"), M{}) {
		t.Fatal("no-argument calendar discovery rejected")
	}
}
func TestCalendarSelectsOnlyCalendarAndReturnsMultipleChoices(t *testing.T) {
	s := testServer(t)
	var writes, calendarCount atomic.Int64
	calendarCount.Store(1)
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := string(must(io.ReadAll(r.Body)))
		switch {
		case strings.Contains(body, "GetUserAvailabilityRequest"):
			fmt.Fprint(w, `<Response><FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse><FreeBusyResponse><ResponseCode>NoError</ResponseCode><FreeBusyView><FreeBusyViewType>FreeBusy</FreeBusyViewType></FreeBusyView></FreeBusyResponse></Response>`)
		case strings.Contains(body, "FindFolder"):
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><RootFolder IncludesLastItemInRange="true">`)
			for i := int64(0); i < calendarCount.Load(); i++ {
				fmt.Fprintf(w, `<CalendarFolder><FolderId Id="calendar-%d"/><DisplayName>Synthetic calendar %d</DisplayName><EffectiveRights><CreateContents>true</CreateContents><Read>true</Read></EffectiveRights></CalendarFolder>`, i, i)
			}
			fmt.Fprint(w, `</RootFolder></Response>`)
		case strings.Contains(body, "GetFolder"):
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarFolder><FolderId Id="calendar-0"/><EffectiveRights><CreateContents>true</CreateContents></EffectiveRights></CalendarFolder></Response>`)
		case strings.Contains(body, "CreateItem"):
			if !strings.Contains(body, `<t:FolderId Id="calendar-0"/>`) {
				t.Error("single calendar not selected")
			}
			writes.Add(1)
			fmt.Fprint(w, `<Response><ResponseCode>NoError</ResponseCode><CalendarItem><ItemId Id="created-event" ChangeKey="synthetic-key"/></CalendarItem></Response>`)
		default:
			t.Error("unexpected EWS request")
		}
	}))
	defer remote.Close()
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "synthetic_calendars", "label": "Synthetic calendars", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": remote.URL, "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
	})
	graph := workflowLinear([]string{"core.trigger", "core.calendar.event_create", "core.finish"})
	graph.Nodes[1].Parameters = M{"subject": "Synthetic appointment", "attendees": []string{"participant@example.test"}, "start": "2026-01-02T09:00:00Z", "end": "2026-01-02T10:00:00Z", "send_invitations": false}
	first := startStandaloneToolRun(t, s, graph)
	s.drainWorkflow(context.Background(), first)
	s.dispatchWorkflowCalendar(context.Background())
	s.drainWorkflow(context.Background(), first)
	policyJob(t, s, func(q *request) {
		if num(q.wfOne(`SELECT count(*) AS n FROM wf_reviews WHERE run_id=$1`, first), "n") != 0 {
			t.Error("single calendar asked unnecessary question")
		}
		out := obj(obj(q.wfOne(`SELECT output FROM wf_runs WHERE id=$1`, first), "output"), "context")
		if obj(out, "tool_result")["status"] != "created" {
			t.Error("calendar not created", out)
		}
	})
	calendarCount.Store(2)
	second := startStandaloneToolRun(t, s, graph)
	s.drainWorkflow(context.Background(), second)
	s.dispatchWorkflowCalendar(context.Background())
	policyJob(t, s, func(q *request) {
		out := obj(obj(q.wfOne(`SELECT output FROM wf_runs WHERE id=$1`, second), "output"), "context")
		result := obj(out, "tool_result")
		if result["status"] != "choice_required" || len(workflowRecords(result["calendars"])) != 2 {
			t.Error("ambiguous calendars not returned to model", out)
		}
	})
	if writes.Load() != 1 {
		t.Fatal("ambiguous calendar selection performed a write")
	}
}

func TestToolSearchIndexesIncrementallyAndReusesContractVectors(t *testing.T) {
	calls := fakeRAGEmbed(t)
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		items := q.toolCatalog()
		profile, err := ragCurrentProfile(q.ragContext())
		if err != nil {
			t.Fatal(err)
		}
		_, remaining := q.toolEmbeddingIndex(q.ragContext(), profile, items, 2)
		if remaining != len(items)-2 || calls.Load() != 2 {
			t.Fatal("index did not make bounded progress", remaining, calls.Load())
		}
		_, again := q.toolEmbeddingIndex(q.ragContext(), profile, items, 0)
		if again != remaining || calls.Load() != 2 {
			t.Fatal("cached vectors were recomputed")
		}
		_, remaining = q.toolEmbeddingIndex(q.ragContext(), profile, items, 100)
		if remaining != 0 {
			t.Fatal("catalog index incomplete")
		}
		before := calls.Load()
		result := q.searchTools("core.review", 3)
		if result["mode"] != "lexical" || workflowRecords(result["items"])[0]["id"] != "core.review" {
			t.Fatal("exact tool ID lost in local search", result["mode"])
		}
		if calls.Load() != before {
			t.Fatal("exact lookup called embedding service")
		}
		result = q.searchTools("подтверждение действия", 3)
		if result["mode"] != "hybrid" || calls.Load() != before+1 {
			t.Fatal("semantic discovery no longer uses cached contract vectors", result["mode"], calls.Load())
		}
	})
}

func TestToolCatalogColdSearchDoesNotBuildVectors(t *testing.T) {
	calls := fakeRAGEmbed(t)
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		result := q.searchTools("core.review", 3)
		if result["mode"] != "lexical" || workflowRecords(result["items"])[0]["id"] != "core.review" {
			t.Fatal("cold discovery lost exact tool match", result)
		}
		if calls.Load() != 0 {
			t.Fatal("interactive discovery started cold indexing")
		}
	})
}

func TestToolCatalogSlowEmbeddingMakesProgress(t *testing.T) {
	var calls atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			// Exceeds both the former three-second inference deadline and the
			// five-second retry gap measured from transaction start.
			select {
			case <-time.After(5300 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		vector := make([]float32, ragDimensions)
		vector[0] = 1
		writeJSON(w, 200, M{"data": []M{{"index": 0, "embedding": vector}}})
	}))
	defer remote.Close()
	t.Setenv("RAG_EMBEDDING_URL", remote.URL)
	s := testServer(t)
	s.indexToolCatalog(context.Background())
	policyJob(t, s, func(q *request) {
		cached := num(q.wfOne(`SELECT count(*) AS n FROM wf_sessions WHERE id LIKE 'tool-vector:%'`), "n")
		if cached != 8 || calls.Load() != 8 {
			t.Fatalf("slow contracts did not make bounded progress: cache=%v calls=%v", cached, calls.Load())
		}
		rows := q.wfRows(`SELECT request_type,outcome,duration_ms FROM llm_recent_requests ORDER BY id`)
		if len(rows) != 8 || num(rows[0], "duration_ms") < 5000 {
			t.Fatal("slow embedding missing from history", rows)
		}
		for _, row := range rows {
			if row["request_type"] != "tool_catalog_index" || row["outcome"] != "success" {
				t.Fatal("catalog work mislabeled or prematurely cancelled", row)
			}
		}
	})
	s.indexToolCatalog(context.Background())
	if calls.Load() != 8 {
		t.Fatal("retry gap was measured from start instead of completion")
	}
}

func TestBackgroundToolSearchWaitsForSlowSemanticEncoder(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := must(io.ReadAll(r.Body))
		if strings.Contains(string(body), "task: search result") {
			select {
			case <-time.After(2300 * time.Millisecond):
			case <-r.Context().Done():
				return
			}
		}
		vector := make([]float32, ragDimensions)
		vector[0] = 1
		writeJSON(w, 200, M{"data": []M{{"index": 0, "embedding": vector}}})
	}))
	defer remote.Close()
	t.Setenv("RAG_EMBEDDING_URL", remote.URL)
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		profile := must(ragCurrentProfile(q.ragContext()))
		_, remaining := q.toolEmbeddingIndex(q.ragContext(), profile, q.toolCatalog(), 100)
		if remaining != 0 {
			t.Fatal("index incomplete", remaining)
		}
		result := q.searchToolsWithin("Найти действие для документа", 3, 8*time.Second, 6*time.Second)
		if result["mode"] != "hybrid" {
			t.Fatal("background search lost semantics after the interactive inference deadline", result["mode"])
		}
	})
}

func TestToolEmbeddingTextKeepsPurposeWithoutLargeSchema(t *testing.T) {
	item := M{"name": "Рендер диаграммы", "description": "Преобразует сохранённый XML в изображение PNG", "instructions": strings.Repeat("Инструкция ", 5000), "input_schema": M{"description": strings.Repeat("SCHEMA_ONLY ", 20000)}, "artifact_io": M{"operation": "render", "input_media_types": []string{"application/xml"}, "output_media_type": "image/png"}}
	text := toolEmbeddingText(item)
	if len([]rune(text)) > 2500 || !strings.Contains(text, "Рендер диаграммы") || !strings.Contains(text, "image/png") || strings.Contains(text, "SCHEMA_ONLY") {
		t.Fatal("semantic text lost its purpose or includes unbounded schema boilerplate")
	}
}
