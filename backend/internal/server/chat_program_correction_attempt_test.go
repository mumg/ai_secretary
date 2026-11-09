package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestChatCorrectionPairsLatestRejectedAttempt(t *testing.T) {
	original := M{"program": "const result=await tools.call('synthetic:export',{});return result;", "assertions": []string{"result.status==='saved'"}}
	rejected := M{"program": "const patched=[];return patched;", "assertions": []string{"correctedSlides.length>0"}}
	oldError := M{"status": "FAILED", "error": "Synthetic export schema failure"}
	p := M{"plan": original, "source_artifact": M{"id": "original-source"}, "error": M{"class": "program", "message": "undeclared correctedSlides"}, "queue": []M{{"key": "export", "tool_id": "synthetic:export"}}, "ledger": M{"export": oldError}}
	agent := M{"decision_error": M{"class": "static_program", "message": "undeclared correctedSlides", "previous_response": rejected, "source_artifact": M{"id": "rejected-source"}}}
	input := chatProgramCorrectionInput(M{}, p, agent)
	if hash(obj(input, "previous_program")) != hash(rejected) || str(obj(input, "previous_program_source"), "id") != "rejected-source" || str(obj(input, "program_error"), "message") != "undeclared correctedSlides" {
		t.Fatal("repair paired an error with a different attempt")
	}
	if obj(input, "program_error")["tool_failures"] != nil || obj(input, "decision_error")["previous_response"] != nil || obj(input, "executed_program")["program"] != nil {
		t.Fatal("old execution or a duplicate candidate confused the current rejection")
	}
	if obj(obj(input, "ledger"), "export")["error"] == nil || obj(obj(agent, "decision_error"), "previous_response")["program"] != rejected["program"] {
		t.Fatal("repair lost execution evidence or mutated its source")
	}
}

func TestChatCorrectionResourcesUseRuntimeIDs(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	file := M{"id": id, "path": "assets/synthetic.png", "media_type": "image/png"}
	input := M{"active_skills": []M{{"id": "synthetic", "files": []M{file}}}, "skill_preparation": M{"result": M{"files": []M{file}}}}
	input["observations"] = []M{{"tool_id": "synthetic:create", "result": M{"files": []M{{"id": "saved-output"}}}}}
	before := hash(input)
	packed := workflowClone(input)
	chatNarrowCorrectionResources(packed)
	if strings.Contains(string(workflowJSON(packed)), id) || !strings.Contains(string(workflowJSON(packed)), "assets/synthetic.png") || hash(input) != before {
		t.Fatal("planner still receives duplicate UUID catalogs or source mutated")
	}
	if hash(packed["observations"]) != hash(input["observations"]) {
		t.Fatal("repair removed created output files")
	}
	vmInput := M{"skill_files": M{"synthetic": []M{file}}}
	out, err := chatProgramRun(context.Background(), `return {id:tools.resource('synthetic','assets/synthetic.png')};`, vmInput, M{}, nil, "fixed", time.Second)
	if err != nil || str(obj(out, "value"), "id") != id {
		t.Fatal("runtime did not resolve the exact resource", err)
	}
	_, err = chatProgramRun(context.Background(), `return tools.resource('synthetic','synthetic.png');`, vmInput, M{}, nil, "fixed", time.Second)
	if err == nil {
		t.Fatal("an invented resource path was accepted")
	}
}

func TestLLMRepeatedRenamedResourceCatalog(t *testing.T) {
	var source strings.Builder
	for cycle := 0; cycle < 4; cycle++ {
		for resource := 0; resource < 24; resource++ {
			fmt.Fprintf(&source, "const asset%dId%d = '00000000-0000-4000-8000-%012d'; ", resource, cycle, resource)
		}
	}
	if !repeatingLLMOutput(source.String()) {
		t.Fatal("renamed repeated catalog escaped loop guard")
	}
	if repeatingLLMOutput(strings.ReplaceAll(source.String(), "const ", "item ")) {
		t.Fatal("ordinary resource data mistaken for declarations")
	}
	failure := llmRepetitionFailure("ChatProgramPlan", source.String())
	if str(failure.invalidDecision, "unparsed_response") != source.String() || !failure.terminal {
		t.Fatal("partial rejected answer lost")
	}
	truncated := llmTruncatedProgramFailure("ChatProgramPlan", `{"program":"unfinished`)
	if !truncated.tokenLimit || !truncated.terminal || truncated.invalidDecision == nil {
		t.Fatal("incomplete JSON was not retained as a failed generation")
	}
}

func TestChatContextValidatesBeforeSaving(t *testing.T) {
	s, _, session, turn := previewFixture(t, 1)
	source := M{"filename": "synthetic.pptx", "slides": []M{{"id": "one"}}}
	saved := contextSave(t, s, turn, M{"title": "Synthetic validated model", "value": source, "validate_tool_id": "synthetic_tools:create"})
	invalid := workflowClone(source)
	invalid["slides"] = []M{{"id": "one"}, {"id": "two"}}
	run := previewRun(t, s, turn, "core.chat_context.save", M{"id": saved["id"], "revision": saved["revision"], "value": invalid, "validate_tool_id": "synthetic_tools:create"})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" {
			t.Fatal("invalid prospective model was saved")
		}
		row := q.chatContextRecord(str(saved, "id"), session, false)
		if num(row, "revision") != num(saved, "revision") || hash(row["value"]) != hash(source) {
			t.Fatal("failed validation changed the saved revision")
		}
	})
}
