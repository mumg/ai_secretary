package server

import (
	"strings"
	"testing"
)

func TestSkillAuthoringDefaultPrefixAndExplicitChoice(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		args := M{"skill_id": "chosen-method", "files": []M{{"path": "SKILL.md", "content": string(skillMarkdown("chosen-method"))}}}
		func() {
			defer func() {
				problem, ok := recover().(apiError)
				if !ok || problem.Status != 422 {
					t.Fatalf("new non-default name accepted without explicit choice: %#v", problem)
				}
			}()
			q.skillAuthoring(args, false)
		}()
		args["allow_custom_name"] = true
		saved := q.skillAuthoring(args, true)
		delete(args, "allow_custom_name")
		args["replace_digest"] = saved["digest"]
		args["files"] = []M{{"path": "SKILL.md", "content": string(skillMarkdown("chosen-method")) + "\nRefined method."}}
		if q.skillAuthoring(args, true)["id"] != "chosen-method" {
			t.Fatal("update renamed an existing skill")
		}
	})
}

func TestSkillAuthoringPreviewSaveAndPreserveResources(t *testing.T) {
	s := testServer(t)
	var initial M
	ragJob(t, s, func(q *request) {
		args := M{"skill_id": "my-synthetic-chat-skill", "files": []M{{"path": "SKILL.md", "content": string(skillMarkdown("my-synthetic-chat-skill"))}, {"path": "references/guide.md", "content": "Синтетический справочник"}}}
		env := M{"context": M{}}
		q.workflowSkillTool(workflowNode{Type: "core.skills.preview", Parameters: args}, env)
		preview := obj(obj(env, "context"), "tool_result")
		if str(preview, "digest") == "" || !boolean(obj(preview, "compatibility"), "installable") || len(q.rows("SELECT id FROM installed_skills")) != 0 {
			t.Fatal("preview mutated installation or failed validation")
		}
		q.workflowSkillTool(workflowNode{Type: "core.skills.save", Parameters: args}, env)
		initial = obj(obj(env, "context"), "tool_result")
		if initial["digest"] != preview["digest"] || len(q.skillSearch("my-synthetic-chat-skill", 10)) != 1 {
			t.Fatal("saved skill not discoverable")
		}
		// Existing binary resources must survive text-only chat edits.
		withAsset := must(inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("my-synthetic-chat-skill"), "references/guide.md": []byte("Синтетический справочник"), "assets/pixel.png": {137, 80, 78, 71, 0, 1, 2, 3}})))
		initial = q.installSkillPackage(withAsset, str(initial, "digest"), nil)
		q.exec("UPDATE installed_skills SET enabled=false WHERE id=$1", initial["id"])
		update := M{"skill_id": initial["id"], "files": []M{{"path": "SKILL.md", "content": string(skillMarkdown("my-synthetic-chat-skill")) + "\nНовое правило."}}, "remove_paths": []string{"references/guide.md"}, "replace_digest": initial["digest"]}
		preview = q.skillAuthoring(update, false)
		saved := q.skillAuthoring(update, true)
		if saved["digest"] != preview["digest"] || boolean(saved, "enabled") {
			t.Fatal("save differs from preview or enabled a disabled skill")
		}
		if len(q.rows("SELECT id FROM skill_files WHERE skill_id=$1 AND path='assets/pixel.png'", initial["id"])) != 1 || len(q.rows("SELECT id FROM skill_files WHERE skill_id=$1 AND path='references/guide.md'", initial["id"])) != 0 {
			t.Fatal("resources lost or explicit deletion ignored")
		}
		if q.skillAuthoring(update, true)["digest"] != saved["digest"] {
			t.Fatal("retry is not idempotent")
		}
	})
}

func TestSkillAuthoringRejectsUnsafeFilesAndStaleReplacement(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		expect := func(status int, run func()) {
			t.Helper()
			defer func() {
				problem, ok := recover().(apiError)
				if !ok || problem.Status != status {
					t.Fatalf("expected status %d, got %#v", status, problem)
				}
			}()
			run()
		}
		for _, name := range []string{"../escape.md", "scripts/run.py", "nested.zip", "assets/code.svg"} {
			expect(422, func() {
				q.skillAuthoring(M{"skill_id": "my-safe-skill", "files": []M{{"path": "SKILL.md", "content": string(skillMarkdown("my-safe-skill"))}, {"path": name, "content": "<svg><script>alert(1)</script></svg>"}}}, true)
			})
		}
		args := M{"skill_id": "my-safe-skill", "files": []M{{"path": "SKILL.md", "content": string(skillMarkdown("my-safe-skill"))}}}
		saved := q.skillAuthoring(args, true)
		args["files"] = []M{{"path": "SKILL.md", "content": string(skillMarkdown("my-safe-skill")) + "\nИзменение."}}
		expect(409, func() { q.skillAuthoring(args, true) })
		args["replace_digest"] = strings.Repeat("0", 64)
		expect(409, func() { q.skillAuthoring(args, true) })
		if q.skillRecord("my-safe-skill", false)["digest"] != saved["digest"] {
			t.Fatal("conflict overwrote existing instructions")
		}
		for _, component := range skillAuthoringComponents() {
			if boolean(component, "side_effects") != (component["id"] == "core.skills.save") {
				t.Fatal("incorrect write classification")
			}
		}
	})
}
