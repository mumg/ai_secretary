package server

import (
	"context"
	"testing"
)

func TestReviewContainsOnlyExplicitWorkflowConfirmations(t *testing.T) {
	s := testServer(t)
	var task, assignment M
	var taskRun, assignmentRun string
	ragJob(t, s, func(q *request) {
		task = q.createTask(M{"title": "Synthetic task confirmation", "status": "NEEDS_CONFIRMATION"})
		assignment = q.createDelegation(M{"title": "Synthetic assignment acceptance", "status": "IN_REVIEW"})
		taskRun = str(q.wfOne(`SELECT id FROM wf_runs WHERE definition_id='builtin.tasks' AND object_id=$1`, task["id"]), "id")
		assignmentRun = str(q.wfOne(`SELECT id FROM wf_runs WHERE definition_id='builtin.assignments' AND object_id=$1`, assignment["id"]), "id")
	})
	s.drainWorkflow(context.Background(), taskRun)
	s.drainWorkflow(context.Background(), assignmentRun)
	if items := call(t, s, "GET", "/api/v1/review", nil, 200).(map[string]any)["items"].([]any); len(items) != 0 {
		t.Fatal("ordinary task or assignment leaked into Review")
	}
	ragJob(t, s, func(q *request) {
		if q.get("tasks", task["id"])["status"] != "NEEDS_CONFIRMATION" || q.get("delegations", assignment["id"])["status"] != "IN_REVIEW" {
			t.Fatal("removing implicit Review changed native confirmation statuses")
		}
	})
	// A user-declared review is still valid, including for a task object.
	definitionID := workflowExplicitTaskConfirmation(t, s)
	var explicitRun string
	ragJob(t, s, func(q *request) {
		input := q.workflowInput("task", str(task, "id"))
		obj(input, "context")["task"] = task
		def := q.workflowDefinition(definitionID)
		run := q.workflowStart(def, workflowDecode(def["graph"]), "step-0", input, "synthetic-explicit-confirmation", "live", "task", str(task, "id"), "", nil)
		explicitRun = str(run, "id")
	})
	s.drainWorkflow(context.Background(), explicitRun)
	page := call(t, s, "GET", "/api/v1/review", nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 1 || page["items"].([]any)[0].(map[string]any)["kind"] != "review" {
		t.Fatal("explicit workflow confirmation is missing")
	}
}

func TestImplicitReviewMigrationPreservesTasksAndExplicitReviews(t *testing.T) {
	s := testServer(t)
	var task M
	var implicitRun, explicitRun string
	explicitDefinition := workflowExplicitTaskConfirmation(t, s)
	ragJob(t, s, func(q *request) {
		task = q.createTask(M{"title": "Synthetic old pending confirmation", "status": "NEEDS_CONFIRMATION"})
		explicitRun = str(q.wfOne(`SELECT id FROM wf_runs WHERE definition_id=$1 AND object_id=$2`, explicitDefinition, task["id"]), "id")
		input := q.workflowInput("task", str(task, "id"))
		obj(input, "context")["task"] = task
		def := q.workflowDefinition("builtin.tasks")
		run := q.workflowStart(def, workflowLegacyTaskConfirmation("task"), "step-0", input, "synthetic-historic-implicit", "live", "task", str(task, "id"), "", nil)
		implicitRun = str(run, "id")
	})
	s.drainWorkflow(context.Background(), implicitRun)
	s.drainWorkflow(context.Background(), explicitRun)
	ragJob(t, s, func(q *request) {
		q.wfExec(`DELETE FROM wf_sessions WHERE id='retire-implicit-task-reviews-v1'`)
		q.workflowRetireImplicitReviews()
		q.workflowRetireImplicitReviews()
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, implicitRun)["state"] != "CANCELLED" {
			t.Fatal("historic implicit confirmation was not retired")
		}
		if q.wfOne(`SELECT state FROM wf_reviews WHERE run_id=$1`, implicitRun)["state"] != "CANCELLED" {
			t.Fatal("historic review remains pending")
		}
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, explicitRun)["state"] != "WAITING_REVIEW" || q.get("tasks", task["id"])["status"] != "NEEDS_CONFIRMATION" {
			t.Fatal("migration changed task status or an explicit workflow")
		}
	})
	page := call(t, s, "GET", "/api/v1/review", nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 1 {
		t.Fatal("only the explicit workflow review should remain")
	}
}
