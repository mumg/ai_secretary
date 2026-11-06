package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAssignmentExplanationContractAndSimulation(t *testing.T) {
	c := assignmentExplanationComponent()
	for _, kind := range []string{"task", "delegation"} {
		if !workflowValidateSchema(obj(c, "parameters_schema"), M{"kind": kind, "id": newID()}) {
			t.Fatal("valid assignment rejected", kind)
		}
	}
	for _, args := range []M{{"kind": "meeting", "id": newID()}, {"kind": "task"}, {"kind": "task", "id": newID(), "repair": true}} {
		if workflowValidateSchema(obj(c, "parameters_schema"), args) {
			t.Fatal("invalid assignment arguments accepted", args)
		}
	}
	if boolean(c, "side_effects") || !boolean(c, "idempotent") {
		t.Fatal("analysis must be read only")
	}
	// A nil DB is intentional: simulation must return before touching live data.
	q := &request{}
	if str(q.workflowAssignmentExplanation(workflowNode{}, M{}, M{"mode": "simulation"}), "status") != "unavailable" {
		t.Fatal("simulation accessed real assignments")
	}
}

func TestAssignmentExplanationEvidenceHistoryAndReadOnly(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.insert("communication_sources", M{"id": "explanation-source", "label": "Тестовый источник", "source_type": "imap", "enabled": false, "settings": M{"password": "synthetic-secret", "username": "owner@example.test", "initial_assignment_days": 7}})
		event := q.createEvent(M{"source_id": "explanation-source", "source_type": "imap", "external_id": "explanation-message", "event_type": "email", "direction": "INCOMING", "author": "sender@example.test", "body": "Подготовь тестовый отчёт.", "occurred_at": time.Now(), "content_hash": "explanation", "raw_headers": M{"private": "synthetic-secret"}})
		task := q.createTask(M{"title": "Тестовый отчёт", "source_event_id": event["id"], "evidence": "Подготовь тестовый отчёт.", "confidence": 0.96, "manually_created": false})
		delegation := q.createDelegation(M{"title": "Проверить тестовый отчёт", "source_event_id": event["id"], "evidence": "Несуществующая цитата", "confidence": 0.9})
		q.insert("delegation_history", M{"delegation_id": delegation["id"], "source_event_id": event["id"], "new_status": "ASSIGNED", "actor": "AI", "explanation": "Тестовое основание"})
		q.insert("delegation_history", M{"delegation_id": delegation["id"], "new_status": "IN_PROGRESS", "old_status": "ASSIGNED", "actor": "USER", "explanation": "Тестовая ручная правка"})
		q.update("delegations", delegation["id"], M{"status": "IN_PROGRESS"})
		before := q.rows(`SELECT id,updated_at,state FROM wf_runs ORDER BY id`)
		taskBefore := q.get("tasks", task["id"])
		delegationBefore := q.get("delegations", delegation["id"])
		a := q.assignmentExplanation("task", str(task, "id"))
		if !boolean(obj(a, "current_checks"), "evidence_present_in_current_text") || obj(a, "source")["id"] != event["id"] || str(obj(a, "current_checks"), "scope") != "current_state_only" {
			t.Fatal("missing evidence or historical qualification", a)
		}
		d := q.assignmentExplanation("delegation", str(delegation, "id"))
		if boolean(obj(d, "current_checks"), "evidence_present_in_current_text") || len(workflowRecords(d["history_latest_first"])) != 2 {
			t.Fatal("unverified quote or missing history", d)
		}
		for _, value := range []M{a, d} {
			encoded, _ := json.Marshal(value)
			if strings.Contains(string(encoded), "synthetic-secret") || len(stringsArray(value["limitations"])) == 0 {
				t.Fatal("secret exposure or unexplained limitations", value)
			}
		}
		assertSame := func(before, after any) {
			x, _ := json.Marshal(before)
			y, _ := json.Marshal(after)
			if string(x) != string(y) {
				t.Fatal("analysis changed stored state")
			}
		}
		assertSame(before, q.rows(`SELECT id,updated_at,state FROM wf_runs ORDER BY id`))
		assertSame(taskBefore, q.get("tasks", task["id"]))
		assertSame(delegationBefore, q.get("delegations", delegation["id"]))
	})
}

func TestAssignmentExplanationManualMissingSourceAndBounds(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		task := q.createTask(M{"title": "Ручная тестовая задача", "description": strings.Repeat("Я", 5000), "manually_created": true})
		a := q.assignmentExplanation("task", str(task, "id"))
		if str(a, "creation_mode") != "manual" || a["source"] != nil || !boolean(obj(a, "object"), "description_truncated") || len([]rune(str(obj(a, "object"), "description"))) > 4000 {
			t.Fatal("manual task or bounds misrepresented", a)
		}
	})
}
