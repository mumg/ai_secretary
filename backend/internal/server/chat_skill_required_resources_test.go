package server

import (
	"strings"
	"testing"
)

func TestChatRequiredSkillResourcesLoadedBeforePlanning(t *testing.T) {
	s := testServer(t)
	markdown := []byte("---\nname: synthetic-required\ndescription: Synthetic required method\nmetadata:\n  secretary:\n    required_resources:\n      - references/guide.md\n---\nApply the required guide.\n")
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": markdown, "references/guide.md": []byte(strings.Repeat("x", 17000) + "GUIDE_COMPLETE")}), "", 201)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	call(t, s, "PUT", "/api/v1/chat/sessions/"+str(session, "id")+"/skills/synthetic-required", M{"active": true}, 200)
	sawGuide := false
	chatWorkflowStepModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["pipeline_phase"] == "assessment" {
			return M{"action": "answer", "answer": "Учебная методика применена.", "completion": M{"status": "achieved", "basis": "Guide loaded"}}
		}
		if !strings.Contains(string(workflowJSON(input["skill_resources"])), "GUIDE_COMPLETE") {
			t.Error("required guide absent before planning")
		} else {
			sawGuide = true
		}
		return syntheticChatBatch()
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Примени учебную методику"}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 60)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !sawGuide {
		t.Fatal("required preparation failed", row["status"], row["error"])
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='skill_preparation' AND details->>'required_by_skill'='synthetic-required'`, turn["id"]), "n") != 2 {
			t.Fatal("required pages repeated or not fully read")
		}
	})
}
