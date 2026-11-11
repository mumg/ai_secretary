package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Checks retained from the removed script executor suites: they cover
// working-context validation, schema diagnostics, decision parsing and skill
// metadata, which the step executor still relies on.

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

func TestChatSchemaDiagnosticSelectsActualBlockType(t *testing.T) {
	schema := toolObject(M{"blocks": M{"type": "array", "items": M{"anyOf": []M{
		toolObject(M{"type": M{"const": "text"}, "text": M{"type": "string"}}, "type", "text"),
		toolObject(M{"type": M{"const": "image"}, "file_id": M{"type": "string"}}, "type", "file_id"),
		toolObject(M{"type": M{"const": "bullets"}, "items": M{"type": "array"}}, "type", "items"),
	}}}}, "blocks")
	problem := workflowSchemaProblem(schema, M{"blocks": []M{{"type": "text", "text": "SYNTHETIC_PRIVATE_SOURCE", "color": "FF0000"}}})
	if !strings.Contains(problem, "color") || !strings.Contains(problem, "/blocks/0") || !strings.Contains(problem, "not allowed") || !strings.Contains(problem, `type="text"`) {
		t.Fatal("missing actionable schema error", problem)
	}
	for _, irrelevant := range []string{"file_id", "items", "bullets", "SYNTHETIC_PRIVATE_SOURCE", "&{"} {
		if strings.Contains(problem, irrelevant) {
			t.Fatal("unrelated union branch or source value leaked", problem)
		}
	}
}

func TestChatStepPlanningAcceptsPresentationFields(t *testing.T) {
	decision := M{"action": "plan", "understanding": M{"goal": "Create a synthetic diagram", "completion_criteria": []string{"Preview shown"}, "scope": []string{"C1"}}, "execution_plan": []M{{"id": "draw", "title": "Create diagram", "expected_result": "Preview shown"}}, "plan": []string{"Create diagram"}, "current_step": "Create diagram", "summary": "Plan for a synthetic diagram"}
	if _, err := parseLLMContent(string(workflowJSON(decision)), "ChatStepPlan"); err != nil {
		t.Fatal(err)
	}
	decision["unexpected"] = true
	_, err := parseLLMContent(string(workflowJSON(decision)), "ChatStepPlan")
	if err == nil || !strings.Contains(err.Error(), "/unexpected (additionalProperties)") {
		t.Fatal("unknown field was not identified", err)
	}
}

func TestPresentationDeclaresMandatoryStyleReading(t *testing.T) {
	root := filepath.Join("..", "..", "..", "skills", "mts-presentation")
	markdown := must(os.ReadFile(filepath.Join(root, "SKILL.md")))
	guide := must(os.ReadFile(filepath.Join(root, "references", "quick-start.md")))
	p, err := inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": markdown, "references/quick-start.md": guide}))
	if err != nil {
		t.Fatal(err)
	}
	paths := stringsArray(obj(obj(p.Metadata, "metadata"), "secretary")["required_resources"])
	found := false
	for _, path := range paths {
		found = found || path == "references/quick-start.md"
	}
	if !found {
		t.Fatal("presentation can start without directly reading its styling guide")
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
	failure := llmRepetitionFailure("ChatStepPlan", source.String())
	if str(failure.invalidDecision, "unparsed_response") != source.String() || !failure.terminal {
		t.Fatal("partial rejected answer lost")
	}
	truncated := llmTruncatedDecisionFailure("ChatStepPlan", `{"action":"batch","calls":[{"tool_id":"unfinished`)
	if !truncated.tokenLimit || !truncated.terminal || truncated.invalidDecision == nil {
		t.Fatal("incomplete JSON was not retained as a failed generation")
	}
}
