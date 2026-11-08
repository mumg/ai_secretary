package server

import "testing"

func syntheticContextSkill() M {
	return M{"metadata": M{"metadata": M{"secretary": M{"context_match": M{
		"object_type": "task", "source_url_regex": `^https://jira\.example\.test/browse/TEAM-[0-9]+$`,
		"text_lines": []string{"Work type: Architecture"},
	}}}}}
}

func syntheticSkillObject() M {
	return M{"type": "task", "data": M{"title": "Synthetic task", "description": "Metadata\nWork type: Architecture\nOther: value", "source": M{"source_url": "https://jira.example.test/browse/TEAM-42"}}}
}

func TestSkillContextMatchRequiresAllConditions(t *testing.T) {
	if !skillMatchesObject(syntheticContextSkill(), syntheticSkillObject()) {
		t.Fatal("matching task context was ignored")
	}
	for _, change := range []func(M){
		func(o M) { o["type"] = "meeting" },
		func(o M) { obj(o, "data")["description"] = "Work type: Architecture review" },
		func(o M) { obj(o, "data")["description"] = "Quoted Work type: Architecture" },
		func(o M) { obj(obj(o, "data"), "source")["source_url"] = "https://jira.example.test/browse/OTHER-42" },
		func(o M) { delete(obj(o, "data"), "source") },
	} {
		o := syntheticSkillObject()
		change(o)
		if skillMatchesObject(syntheticContextSkill(), o) {
			t.Fatal("partial or unrelated context activated the method", o)
		}
	}
	skill := syntheticContextSkill()
	obj(obj(obj(obj(skill, "metadata"), "metadata"), "secretary"), "context_match")["source_url_regex"] = "["
	if skillMatchesObject(skill, syntheticSkillObject()) || skillMatchesObject(M{}, syntheticSkillObject()) {
		t.Fatal("malformed or absent rule matched")
	}
}

func TestChatContextSkillActivationAndWithdrawal(t *testing.T) {
	s := testServer(t)
	ragJob(t, s, func(q *request) {
		markdown := []byte("---\nname: my-synthetic-method\ndescription: Synthetic method\nmetadata:\n  secretary:\n    context_match:\n      object_type: task\n      source_url_regex: '^https://jira\\.example\\.test/browse/TEAM-[0-9]+$'\n      text_lines:\n        - 'Work type: Architecture'\n---\nUse the saved source. External changes require the user's request.\n")
		p := must(inspectSkillPackage(skillArchive(t, map[string][]byte{"SKILL.md": markdown})))
		q.installSkillPackage(p, "", nil)
		original := M{"query": "Move this node", "object_context": syntheticSkillObject()}
		candidates := q.chatSkillCandidates(original, "Move this node", 8)
		if len(candidates) == 0 || candidates[0]["id"] != p.Name || !boolean(candidates[0], "context_matched") {
			t.Fatal("short follow-up lost the task's method", candidates)
		}
		agent := M{}
		q.chatActivateContextSkills(original, agent)
		active := q.chatActiveSkills(agent)
		if len(active) != 1 || str(active[0], "instructions") == "" || active[0]["status"] != "active" {
			t.Fatal("matched method not loaded", active)
		}
		q.skillDependencyCatalog = map[string][]M{"synthetic:read": {{"id": "synthetic:read"}}}
		q.exec("UPDATE installed_skills SET requirements=$2 WHERE id=$1", p.Name, workflowJSON(M{"tools": []M{{"package_id": "synthetic", "tool_id": "read"}}}))
		q.chatActivateContextSkills(original, agent)
		if len(workflowRecords(agent["loaded"])) == 0 || len(workflowRecords(agent["skills"])) == 0 {
			t.Fatal("fixture did not activate the tool dependency")
		}
		agent["loaded"] = chatMergeTools([]M{{"id": "synthetic:newly_discovered"}}, workflowRecords(agent["loaded"]), 24)
		q.chatActivateContextSkills(original, agent)
		if workflowRecords(agent["loaded"])[0]["id"] != "synthetic:newly_discovered" {
			t.Fatal("automatic skill refresh displaced the latest discovery")
		}
		q.exec("UPDATE installed_skills SET enabled=false WHERE id=$1", p.Name)
		q.chatActivateContextSkills(original, agent)
		if len(workflowRecords(agent["skills"])) != 0 {
			t.Fatal("disabled method remained active")
		}
		q.exec("UPDATE installed_skills SET enabled=true WHERE id=$1", p.Name)
		q.chatActivateContextSkills(original, agent)
		q.exec("UPDATE installed_skills SET requirements=$2 WHERE id=$1", p.Name, workflowJSON(M{"tools": []M{{"package_id": "synthetic-missing", "tool_id": "read"}}}))
		q.chatActivateContextSkills(original, agent)
		if len(workflowRecords(agent["skills"])) != 0 {
			t.Fatal("method with missing mandatory tools activated")
		}
		q.exec("UPDATE installed_skills SET requirements='{}'::jsonb WHERE id=$1", p.Name)
		q.chatActivateContextSkills(original, agent)
		q.chatActivateContextSkills(M{"query": "Unrelated request"}, agent)
		if len(workflowRecords(agent["skills"])) != 0 || len(q.rows("SELECT id FROM tasks")) != 0 {
			t.Fatal("method leaked to unrelated context or activation performed work")
		}
	})
}
