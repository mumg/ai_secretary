package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArtifactTextRejectsInventedDeadlineAndRechecksRevision(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Подготовь памятку: проверить сроки, согласовать бюджет, назначить ответственного. Сохрани текстовым файлом и покажи.", false)
	reviews := 0
	chatWorkflowModel(t, s, func(M) any { t.Fatal("unexpected model phase"); return nil }, nil, func(input M) any {
		reviews++
		if input["user_request"] != turn["query"] || str(input, "text") == "" {
			t.Error("review lacks actual user request or saved source")
		}
		if strings.Contains(str(input, "text"), "до конца") {
			return M{"faithful": false, "issues": []string{"Срок до конца недели не задан пользователем"}, "permissions": []string{}}
		}
		return M{"faithful": true, "issues": []string{}, "permissions": []string{}}
	})
	state := M{"text_content_pending": true}
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		publish := func(text string) {
			doc := obj(state, "document")
			file := q.saveToolFileMedia(M{}, M{"filename": "memo.txt"}, []byte(text), nil, true, "text/plain")
			state["document"] = q.artifactPublish(turn, str(doc, "id"), int(num(doc, "revision")), "Учебная памятка", "text/plain", file, nil, nil, nil, nil)
		}
		publish("Проверить сроки, согласовать бюджет, назначить ответственного. Срок выполнения: до конца недели.")
		if problem := q.artifactPipelineTextContentProblem(turn, state); problem == "" || !boolean(state, "text_content_pending") {
			t.Fatal("unconfirmed deadline passed delivery gate", problem, state)
		}
		check(json.Unmarshal(workflowJSON(state), &state))
		publish("Проверить сроки, согласовать бюджет, назначить ответственного.")
		if problem := q.artifactPipelineTextContentProblem(turn, state); problem != "" || boolean(state, "text_content_pending") {
			t.Fatal("corrected source not accepted", problem)
		}
		if problem := q.artifactPipelineTextContentProblem(turn, state); problem != "" || reviews != 2 {
			t.Fatal("accepted revision was not cached", problem, reviews)
		}
		if num(obj(state, "document"), "revision") != 2 || num(q.one("SELECT count(*) n FROM chat_previews WHERE request_id=$1", turn["id"]), "n") != 0 {
			t.Fatal("source history lost or rejected prose shown prematurely")
		}
	})
}
