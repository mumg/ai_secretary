package server

import (
	"strings"
	"testing"
)

func TestSkillSearchMatchesInflectionsWithoutStopWordNoise(t *testing.T) {
	s := testServer(t)
	for _, item := range []struct{ id, description string }{{"synthetic-presentation", "Создание презентаций и оформление слайдов"}, {"synthetic-adr", "Подготовка ADR: архитектурных решений"}} {
		markdown := strings.Replace(string(skillMarkdown(item.id)), "description: Synthetic skill", "description: "+item.description, 1)
		installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte(markdown)}), "", 201)
		policySQL(t, s, `UPDATE installed_skills SET description=$2 WHERE id=$1`, item.id, item.description)
	}
	policyJob(t, s, func(q *request) {
		for _, query := range []string{"презентация", "презентацию", "презентации", "создай презентацию"} {
			items := q.skillSearch(query, 10)
			if len(items) == 0 || items[0]["id"] != "synthetic-presentation" {
				t.Error("a Russian inflection loses the applicable method", query)
			}
		}
		if len(q.skillSearch("в и по для мне это", 10)) != 0 {
			t.Error("stop words return unrelated methods")
		}
		if got := q.skillSearch("Напиши ADR по учебному решению", 10); len(got) == 0 || got[0]["id"] != "synthetic-adr" {
			t.Error("ADR method is not ranked first")
		}
	})
}

func TestApplicableSkillRoutesTextTaskBeforeConversationAnswer(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-adr")}), "", 201)
	original := chatContextFixture(t, s, "", "Напиши ADR по учебному решению без создания файла", false)
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "conversation"}
		}
		return "Учебный ответ"
	}, nil, nil, nil, nil, nil, func(M) any { return M{"skill_ids": []string{"synthetic-adr"}} })
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": original["id"]}
		result := q.chatManageWorkflow(original, func(chatUpdate) {})
		if !boolean(result, "tool_agent") {
			t.Fatal("conversation route bypasses mandatory method preparation", result)
		}
	})
}

func TestApplicableSkillIsLoadedAndCannotBeSkippedAtCompletion(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-adr")}), "", 201)
	original := chatContextFixture(t, s, "", "Напиши ADR по учебному решению", false)
	selections := 0
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, nil, nil, nil, func(M) any { selections++; return M{"skill_ids": []string{"synthetic-adr"}} })
	policyJob(t, s, func(q *request) {
		agent := M{}
		q.chatLoadTaskSkills(original, agent)
		q.chatLoadTaskSkills(original, agent)
		active := q.chatActiveSkills(agent)
		if selections != 1 || len(active) != 1 || !strings.Contains(str(active[0], "instructions"), "Synthetic style") {
			t.Fatal("mandatory instructions were not loaded or applicability was repeatedly generated", selections, active)
		}
		agent["skills"] = []M{}
		if q.chatRequiredSkillsProblem(agent) == "" {
			t.Fatal("missing required method is accepted")
		}
		verdict := q.chatCompletionReview(original, M{}, agent, M{"completion": M{"status": "achieved"}}, nil, nil)
		if boolean(verdict, "valid") {
			t.Fatal("an achieved answer bypassed the required method")
		}
	})
}
