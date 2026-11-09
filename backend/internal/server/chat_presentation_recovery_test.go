package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestChatReplanKeepsCompletedPrefix(t *testing.T) {
	steps := []M{
		{"id": "content", "title": "Prepare synthetic content", "expected_result": "Content saved"},
		{"id": "theme", "title": "Apply theme", "expected_result": "Content preserved"},
		{"id": "preview", "title": "Show layout", "expected_result": "Preview shown"},
		{"id": "deliver", "title": "Deliver", "expected_result": "Reply sent"},
	}
	state, problem := chatExecutionPlanCandidate(M{"execution_plan": steps}, M{})
	if problem != "" {
		t.Fatal(problem)
	}
	state["cursor"] = 2
	state["completed"] = []M{{"step_id": "content", "artifact": M{"id": newID()}}, {"step_id": "theme", "artifact": M{"id": newID()}}}
	agent := M{"execution_plan": state}
	before := hash(state)
	repeated, problem := chatExecutionPlanCandidate(M{"execution_plan": steps, "replan_reason": "Repair preview arguments"}, agent)
	if problem != "" || hash(repeated) != before {
		t.Fatal("repeated plan reset its cursor or evidence", problem)
	}
	revised := workflowRecords(workflowClone(M{"steps": steps})["steps"])
	revised[2]["expected_result"] = "Preview shown using the saved layout reference"
	kept, problem := chatExecutionPlanCandidate(M{"execution_plan": revised, "replan_reason": "Clarify preview result"}, agent)
	if problem != "" || num(kept, "cursor") != 2 || str(chatExecutionPlanCurrent(kept), "id") != "preview" || hash(kept["completed"]) != hash(state["completed"]) {
		t.Fatal("revised remainder lost its completed prefix", problem)
	}
	onlyRemaining, problem := chatExecutionPlanCandidate(M{"execution_plan": revised[2:], "replan_reason": "Only the remaining work"}, agent)
	if problem != "" || num(onlyRemaining, "cursor") != 0 || str(chatExecutionPlanCurrent(onlyRemaining), "id") != "preview" {
		t.Fatal("remaining-only plan was not accepted", problem)
	}
	changedDone := workflowRecords(workflowClone(M{"steps": revised})["steps"])
	changedDone[0]["expected_result"] = "Another content operation"
	if _, problem := chatExecutionPlanCandidate(M{"execution_plan": changedDone, "replan_reason": "Repair content"}, agent); !strings.Contains(problem, "already completed") {
		t.Fatal("completed ID was silently redefined", problem)
	}
	if _, problem := chatExecutionPlanCandidate(M{"execution_plan": []M{steps[2], steps[0]}, "replan_reason": "Wrong order"}, agent); !strings.Contains(problem, "already completed") {
		t.Fatal("completed work was scheduled after unfinished work", problem)
	}
	if hash(state) != before {
		t.Fatal("candidate validation mutated the accepted plan")
	}
}

func TestChatResolvedRuntimeErrorsLeaveCurrentContext(t *testing.T) {
	saved := M{"status": "COMPLETED", "tool_id": "core.chat_context.save", "run_id": newID()}
	failed := M{"status": "FAILED", "tool_id": "synthetic:preview", "run_id": newID(), "errors": []M{{"error": "Synthetic active tool failure"}}}
	agent := M{"observations": []M{
		{"status": "program_error", "error": M{"message": "OLD_SYNTHETIC_TYPE_ERROR"}},
		saved, failed,
		{"status": "program_stage_interrupted", "error": M{"message": "OLD_SYNTHETIC_TYPE_ERROR"}, "artifact": M{"id": newID()}},
	}}
	chatResolveRejectedDecisions(agent)
	rows := workflowRecords(agent["observations"])
	if len(rows) != 3 || hash(rows[0]) != hash(saved) || hash(rows[1]) != hash(failed) || !boolean(rows[2], "superseded") || rows[2]["artifact"] == nil {
		t.Fatal("resolving an error dropped execution evidence or an active tool failure")
	}
	if strings.Contains(string(workflowJSON(rows)), "OLD_SYNTHETIC_TYPE_ERROR") {
		t.Fatal("resolved runtime error still looks like the current failure")
	}
}

func syntheticProtectedPresentation() (M, []string) {
	slides, paths := []M{}, []string{}
	for i := 0; i < 10; i++ {
		count := 7
		if i < 6 {
			count = 8
		}
		items := []string{}
		for j := 0; j < count; j++ {
			items = append(items, fmt.Sprintf("Synthetic fact %d.%d", i+1, j+1))
		}
		slides = append(slides, M{"id": fmt.Sprintf("unit-%d", i+1), "title": fmt.Sprintf("Synthetic page %d", i+1), "notes": strings.Join(items, "\n"), "blocks": []M{{"type": "bullets", "items": items, "x": 1}}})
		for _, path := range []string{"id", "title", "notes", "blocks/0/items"} {
			paths = append(paths, fmt.Sprintf("/slides/%d/%s", i, path))
		}
	}
	return M{"filename": "synthetic.pptx", "slides": slides, "theme": M{"accent": "000000"}}, paths
}

func TestChatContextPreservationRejectsLostContent(t *testing.T) {
	source, paths := syntheticProtectedPresentation()
	before := hash(source)
	styled := workflowClone(source)
	obj(styled, "theme")["accent"] = "FF0032"
	slides := workflowRecords(styled["slides"])
	for _, slide := range slides {
		blocks := workflowRecords(slide["blocks"])
		blocks[0]["x"] = 0.6
		slide["blocks"] = blocks
	}
	styled["slides"] = slides
	if problem := chatContextPreservationProblem(source, styled, paths); problem != "" {
		t.Fatal("style-only change was rejected", problem)
	}
	for _, field := range []string{"id", "notes", "items"} {
		bad := workflowClone(styled)
		pages := workflowRecords(bad["slides"])
		slide := pages[0]
		if field == "items" {
			blocks := workflowRecords(slide["blocks"])
			blocks[0]["items"] = []string{}
			slide["blocks"] = blocks
		} else {
			delete(slide, field)
		}
		bad["slides"] = pages
		if problem := chatContextPreservationProblem(source, bad, paths); problem == "" || strings.Contains(problem, "Synthetic fact") {
			t.Fatal("loss passed or source text leaked through diagnostics", field, problem)
		}
	}
	if hash(source) != before {
		t.Fatal("content validation mutated the source")
	}
}

func TestChatContextGuardedSaveIsAtomicAndScoped(t *testing.T) {
	s, _, session, turn := previewFixture(t)
	source, paths := syntheticProtectedPresentation()
	saved := contextSave(t, s, turn, M{"title": "Synthetic source", "value": source})
	for _, failure := range []string{"content", "revision", "foreign"} {
		t.Run(failure, func(t *testing.T) {
			candidate := workflowClone(source)
			guard := M{"id": saved["id"], "revision": saved["revision"], "paths": paths}
			switch failure {
			case "content":
				pages := workflowRecords(candidate["slides"])
				pages[0]["notes"] = ""
				candidate["slides"] = pages
			case "revision":
				guard["revision"] = 2
			case "foreign":
				other := chatContextFixture(t, s, "", "Другой учебный разговор", false)
				foreign := contextSave(t, s, other, M{"title": "Other synthetic source", "value": source})
				guard["id"] = foreign["id"]
			}
			title := "Rejected synthetic " + failure
			run := previewRun(t, s, turn, "core.chat_context.save", M{"title": title, "value": candidate, "preserve": guard})
			policyJob(t, s, func(q *request) {
				if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" || num(q.one("SELECT count(*) n FROM chat_context_items WHERE session_id=$1 AND title=$2", session, title), "n") != 0 {
					t.Fatal("rejected guarded save published a damaged object")
				}
				if hash(obj(q.chatContextRecord(str(saved, "id"), session, false), "value")) != hash(source) {
					t.Fatal("rejected copy changed its source")
				}
			})
		})
	}
	styled := workflowClone(source)
	obj(styled, "theme")["accent"] = "FF0032"
	copy := contextSave(t, s, turn, M{"title": "Synthetic styled copy", "value": styled, "preserve": M{"id": saved["id"], "revision": saved["revision"], "paths": paths}})
	if copy["id"] == saved["id"] || hash(copy["value"]) != hash(styled) {
		t.Fatal("valid guarded copy was not saved intact")
	}
}

func TestChatStepMetadataExposesSavedModelShape(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Учебный макет", false)
	other := chatContextFixture(t, s, "", "Другая учебная сессия", false)
	policyJob(t, s, func(q *request) {
		source, _ := syntheticProtectedPresentation()
		model := q.chatProgramStoreArtifact(turn, "", "Synthetic saved layout", source)
		foreign := q.chatProgramStoreArtifact(other, "", "Foreign synthetic layout", source)
		for _, variant := range []string{"facts", "facts_and_reference", "stale", "foreign"} {
			target := workflowClone(model)
			if variant == "stale" {
				target["revision"] = 2
			}
			if variant == "foreign" {
				target = foreign
			}
			output := M{"model_output": M{"facts": M{"saved_id": target["id"], "revision": target["revision"], "slides_count": 10}}}
			if variant == "facts_and_reference" {
				obj(output, "model_output")["artifacts"] = []M{target}
			}
			outer := q.chatProgramStoreArtifact(turn, "", "Synthetic metadata wrapper", M{"result": output})
			agent := M{}
			q.chatProgramBindStepResult(agent, M{"execution_step_id": "content"}, outer, output, turn)
			ref := obj(obj(agent, "step_artifacts"), "content")
			if variant == "stale" || variant == "foreign" {
				if ref["id"] != outer["id"] {
					t.Fatal("stale or foreign reference was selected", variant)
				}
			} else if ref["id"] != model["id"] || str(ref, "path") != "" || structureProperty(obj(ref, "structure"), "slides", "*", "id")["type"] != "string" {
				t.Fatal("saved model shape is hidden behind factual metadata", variant)
			}
		}
	})
}
