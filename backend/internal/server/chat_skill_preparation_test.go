package server

import (
	"strings"
	"testing"
)

func prepareSkillDecision(id string, args M) M {
	return M{"action": "prepare_skills", "calls": []M{{"tool_id": id, "arguments": args}}}
}

func TestChatSkillPreparationRejectsWritesAndInvalidatesResources(t *testing.T) {
	s := testServer(t)
	installed := installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte("OLD_PRIVATE_GUIDE")}), "", 201)
	original := chatContextFixture(t, s, "", "Учебная методика", false)
	agent := M{}
	policyJob(t, s, func(q *request) {
		q.chatPrepareSkills(prepareSkillDecision("core.create_task", M{"title": "Forbidden write"}), agent, original)
		if num(q.one(`SELECT count(*) n FROM tasks WHERE title='Forbidden write'`), "n") != 0 || len(workflowRecords(agent["skill_preparation"])) != 1 {
			t.Fatal("preparation dispatched unrelated tool")
		}
		q.chatPrepareSkills(prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"}), agent, original)
		id := q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-method' AND path='references/guide.md'`)["id"]
		q.chatPrepareSkills(prepareSkillDecision("core.skills.read_file", M{"file_id": id}), agent, original)
		if !strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("fixture reference not loaded")
		}
		q.exec(`UPDATE installed_skills SET enabled=false WHERE id='synthetic-method'`)
		if strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("disabled instructions still exposed")
		}
		q.exec(`UPDATE installed_skills SET enabled=true WHERE id='synthetic-method'`)
	})
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte("NEW_GUIDE")}), "?replace_digest="+str(installed, "digest"), 200)
	policyJob(t, s, func(q *request) {
		if strings.Contains(string(workflowJSON(q.chatSkillResourceContext(agent["skill_resource_refs"], q.chatActiveSkills(agent)))), "OLD_PRIVATE_GUIDE") {
			t.Fatal("stale reference survived package update")
		}
	})
}
