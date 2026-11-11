package server

import (
	"testing"
	"time"
)

func chatSkillItem(t *testing.T, response any, id string) M {
	t.Helper()
	for _, item := range workflowRecords(M(response.(map[string]any))["items"]) {
		if item["id"] == id {
			return item
		}
	}
	t.Fatalf("skill %s missing", id)
	return nil
}

func TestChatSkillSelectionIsLocalPersistentAndBounded(t *testing.T) {
	s := testServer(t)
	for _, id := range []string{"my-alpha", "my-beta", "my-gamma", "my-delta"} {
		installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown(id)}), "", 201)
	}
	a := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	b := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	path := "/api/v1/chat/sessions/" + str(a, "id") + "/skills"
	if boolean(chatSkillItem(t, call(t, s, "GET", path, nil, 200), "my-alpha"), "active") {
		t.Fatal("fresh independent conversation inherited an active method")
	}
	for _, id := range []string{"my-alpha", "my-beta", "my-gamma"} {
		if !boolean(chatSkillItem(t, call(t, s, "PUT", path+"/"+id, M{"active": true}, 200), id), "active") {
			t.Fatal("selected method not activated")
		}
	}
	call(t, s, "PUT", path+"/my-delta", M{"active": true}, 422)
	if boolean(chatSkillItem(t, call(t, s, "GET", "/api/v1/chat/sessions/"+str(b, "id")+"/skills", nil, 200), "my-alpha"), "active") {
		t.Fatal("selection leaked to a different conversation")
	}
	ragJob(t, s, func(q *request) {
		original := M{"session_id": a["id"]}
		agent := M{}
		q.chatActivateContextSkills(original, agent)
		if len(q.chatActiveSkills(agent)) != 3 || !q.chatHasSelectedSkills(original) {
			t.Fatal("persisted choices missing from an ordinary chat's next inference")
		}
		if !boolean(q.skillRecord("my-alpha", false), "enabled") {
			t.Fatal("selection changed the globally installed skill")
		}
	})
	call(t, s, "PUT", path+"/my-alpha", M{"active": false}, 200)
	call(t, s, "PUT", path+"/my-delta", M{"active": true}, 200)
	if boolean(chatSkillItem(t, call(t, s, "GET", path, nil, 200), "my-alpha"), "active") {
		t.Fatal("unchecked choice reactivated")
	}
	ragJob(t, s, func(q *request) { q.exec("UPDATE installed_skills SET enabled=false WHERE id='my-beta'") })
	item := chatSkillItem(t, call(t, s, "GET", path, nil, 200), "my-beta")
	if boolean(item, "active") || boolean(item, "available") || str(item, "reason") == "" {
		t.Fatal("globally disabled skill displayed as available", item)
	}
	call(t, s, "PUT", path+"/my-beta", M{"active": true}, 422)
	call(t, s, "PUT", path+"/my-beta", M{"active": false}, 200)
	call(t, s, "PUT", path+"/my-alpha", M{"active": true}, 200)
	ragJob(t, s, func(q *request) {
		agent := M{}
		q.chatActivateContextSkills(M{"session_id": a["id"]}, agent)
		q.exec("UPDATE installed_skills SET requirements=$2 WHERE id=$1", "my-gamma", workflowJSON(M{"tools": []M{{"package_id": "synthetic-missing", "tool_id": "read"}}}))
		q.chatActivateContextSkills(M{"session_id": a["id"]}, agent)
		for _, skill := range q.chatActiveSkills(agent) {
			if skill["id"] == "my-gamma" {
				t.Fatal("an already pinned selection kept running without mandatory tools")
			}
		}
	})
}

func TestChatSkillUncheckOverridesAutoAndWorkingContext(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("my-context-method")}), "", 201)
	var task M
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE installed_skills SET metadata=$2 WHERE id=$1", "my-context-method", workflowJSON(syntheticContextSkill()["metadata"]))
		q.insert("communication_sources", M{"id": "synthetic-skill-source", "source_type": "plugin", "label": "Synthetic source"})
		event := q.insert("communication_events", M{"source_id": "synthetic-skill-source", "source_type": "plugin", "external_id": "TEAM-42", "event_type": "task", "direction": "INCOMING", "body": "Synthetic source", "occurred_at": time.Now(), "content_hash": "synthetic-method-event", "source_url": "https://jira.example.test/browse/TEAM-42"})
		task = q.createTask(M{"title": "Synthetic task", "description": "Work type: Architecture", "manually_created": true})
		q.exec("UPDATE tasks SET source_event_id=$2 WHERE id=$1", task["id"], event["id"])
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	path := "/api/v1/chat/sessions/" + str(session, "id") + "/skills"
	if !boolean(chatSkillItem(t, call(t, s, "GET", path, nil, 200), "my-context-method"), "active") {
		t.Fatal("automatic context method not checked")
	}
	call(t, s, "PUT", path+"/my-context-method", M{"active": false}, 200)
	ragJob(t, s, func(q *request) {
		original := M{"session_id": session["id"], "object_context": syntheticSkillObject()}
		agent := M{}
		// An older artifact or an agent's read must not undo the user's choice.
		chatRememberSkill(agent, q.skillRead("my-context-method"))
		q.chatActivateContextSkills(original, agent)
		if len(q.chatActiveSkills(agent)) != 0 {
			t.Fatal("manual deactivation lost to auto selection or a restored pin")
		}
	})
	if boolean(chatSkillItem(t, call(t, s, "GET", path, nil, 200), "my-context-method"), "active") {
		t.Fatal("popup lost deactivation after refresh")
	}
	call(t, s, "PUT", path+"/my-context-method", M{"active": true}, 200)
}
