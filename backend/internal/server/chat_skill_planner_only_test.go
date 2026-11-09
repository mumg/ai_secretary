package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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

func TestSkillInstructionsStayWithPlannerOutsideVM(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Учебная методика", false)
	policyJob(t, s, func(q *request) {
		input := M{"active_skills": []M{{"id": "synthetic", "status": "active", "instructions": "PRIVATE_SKILL_INSTRUCTIONS"}}, "skill_resources": []M{
			{"status": "loaded", "result": M{"path": "references/guide.md", "text": "PRIVATE_GUIDE_INSTRUCTIONS"}},
			{"status": "loaded", "result": M{"path": "references/theme.json", "text": `{"accent":"001122"}`}},
		}}
		before := hash(input)
		vm := q.chatProgramMaterializedInput(input, original)
		if strings.Contains(string(workflowJSON(vm)), "PRIVATE_") || hash(input) != before {
			t.Fatal("method leaked into VM or planner input mutated")
		}
		out, err := chatProgramRun(context.Background(), `const template=input.skill_resources.find(r=>r.result.path.endsWith('.json'));return JSON.parse(template.result.text);`, vm, M{}, nil, "fixed", time.Second)
		if err != nil || obj(out, "value")["accent"] != "001122" {
			t.Fatal("structured template data became unavailable", err)
		}
	})
}
