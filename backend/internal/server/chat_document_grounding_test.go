package server

import (
	"strings"
	"testing"
)

func TestReviewEvidenceKeepsUserSourceWithoutSkillResourceBodies(t *testing.T) {
	s := testServer(t)
	method := strings.Repeat("INTERNAL-METHOD-AND-ASSETS ", 2000)
	source := "Группа предложила обсудить защиту оборудования. Исполнитель и срок не назначены."
	rows := []M{
		{"tool_id": "core.skills.read", "status": "COMPLETED", "result": M{"id": "synthetic-method", "digest": "method-digest", "enabled": true, "instructions": method, "files": []M{{"id": newID(), "path": "assets/image.png", "sha256": "asset-digest", "skill_id": "synthetic-method"}}}},
		{"tool_id": "core.skills.read_file", "status": "COMPLETED", "result": M{"id": newID(), "path": "references/method.md", "text": method, "sha256": "resource-digest", "offset": 0, "next_offset": nil, "total": len(method)}},
		{"tool_id": "core.files.read_text", "status": "COMPLETED", "result": M{"text": source, "offset": 0, "next_offset": nil}},
	}
	before := hash(rows)
	policyJob(t, s, func(q *request) {
		observations := q.chatPolicyObservations(rows)
		if strings.Contains(string(workflowJSON(observations)), "INTERNAL-METHOD-AND-ASSETS") {
			t.Error("Review evidence received method bodies instead of concise provenance")
		}
		if str(obj(observations[2], "result"), "text") != source || str(obj(observations[1], "result"), "sha256") != "resource-digest" {
			t.Error("Review evidence lost the primary source or resource provenance")
		}
		if hash(rows) != before {
			t.Fatal("Model projection changed durable evidence")
		}
		if len(workflowJSON(observations))*10 >= len(workflowJSON(rows)) {
			t.Fatal("Large methods and inventories still dominate review context")
		}
	})
}

// The model is a controlled verifier here: this checks the evidence and draft
// that reach both reviews, not the accuracy of a particular external LLM.
func TestDocumentReviewsRetainPrimarySourceDespiteLossySummary(t *testing.T) {
	s := testServer(t)
	source := "Архитектор рекомендует обратиться к сетевой команде. Руководитель отметил необходимость защиты оборудования. Ответственные и сроки не назначены."
	bad := "Архитектор свяжется с сетевой командой. Руководитель обязан обеспечить защиту оборудования."
	good := "Рекомендовано обратиться к сетевой команде и проработать защиту оборудования. Ответственные и сроки не назначены."
	original := M{"query": "Подготовь презентацию по обсуждению", "object_context": M{"type": "result", "data": M{"summary": bad, "source": M{"body": source}}}}
	tool := M{"id": "synthetic_office:create_presentation", "binary_output": true}
	args := M{"slides": []M{{"blocks": []M{{"type": "text", "text": bad}}}}}
	checks := 0
	verify := func(input M) bool {
		checks++
		if str(obj(obj(obj(input, "object_context"), "data"), "source"), "body") != source {
			t.Error("Document review lost primary evidence and trusted the lossy summary")
		}
		return !strings.Contains(string(workflowJSON(input)), `"text":"`+bad+`"`)
	}
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, func(input M) any {
		return M{"valid": verify(input), "issues": []string{"Проверить статус рекомендации."}}
	})
	policyJob(t, s, func(q *request) {
		decision := M{"answer": "Презентация подготовлена.", "completion": M{"status": "achieved", "basis": "Файл сохранён."}}
		bad := []M{{"tool_id": tool["id"], "arguments": args, "status": "COMPLETED", "result": M{"download_url": "/api/v1/files/11111111-2222-4333-8444-555555555555/download"}}}
		if boolean(q.chatCompletionReview(original, M{}, M{}, decision, bad, []M{tool}), "valid") {
			t.Error("Unfounded assignment passed the completion review")
		}
		args = M{"slides": []M{{"blocks": []M{{"type": "text", "text": good}}}}}
		obs := []M{{"tool_id": tool["id"], "arguments": args, "status": "COMPLETED", "result": M{"download_url": "/api/v1/files/11111111-2222-4333-8444-555555555555/download"}}}
		if !boolean(q.chatCompletionReview(original, M{}, M{}, decision, obs, []M{tool}), "valid") {
			t.Error("Corrected artifact lost its evidence at completion")
		}
		if obj(obj(q.chatModelObjectContext(original["object_context"]), "data"), "source")["body"] != nil {
			t.Error("Ordinary planning unnecessarily repeats the transcript")
		}
	})
	if checks != 2 {
		t.Fatal("Missing document reviews", checks)
	}
}

func TestPreviewCompletionReviewUsesSavedDraftScope(t *testing.T) {
	s, _, _, turn := previewFixture(t)
	spec := previewSpec()
	spec["slides"] = workflowRecords(spec["slides"])[:1]
	saved := contextSave(t, s, turn, M{"title": "Synthetic complete draft", "value": spec})
	installSkill(t, s, append(skillMarkdown("synthetic-complete-method"), []byte("\nPrepare all requested topics before showing the selected page.\n")...), "", 201)
	agent := M{}
	policyJob(t, s, func(q *request) { chatRememberSkill(agent, q.skillRead("synthetic-complete-method")) })
	checks := 0
	chatWorkflowModel(t, s, func(M) any { return M{} }, nil, nil, func(input M) any {
		checks++
		active := workflowRecords(input["active_skills"])
		if len(active) != 1 || !strings.Contains(str(active[0], "instructions"), "Prepare all requested topics") {
			t.Fatal("Skill method was lost at the independent completion check")
		}
		index := workflowRecords(input["working_context"])
		if len(index) != 1 || index[0]["id"] != saved["id"] {
			t.Fatal("Review did not receive the server-owned artifact index", index)
		}
		complete := num(obj(index[0], "overview"), "pages_count") == 3
		return M{"valid": complete, "issues": []string{"Cover all three requested topics in the saved draft before declaring preparation complete."}}
	})
	original := M{"id": turn["id"], "session_id": turn["session_id"], "query": "Подготовь всю презентацию из трёх слайдов: цель, масштаб и срок. Сначала покажи только титульный слайд, файл пока не создавай."}
	decision := M{"answer": "Титульный слайд показан. Остальные можно добавить позже.", "completion": M{"status": "achieved", "basis": "First page rendered"}}
	observations := []M{{"tool_id": "synthetic:preview", "status": "COMPLETED", "result": M{"status": "rendered", "pages": []M{{"position": 0}}}}}
	policyJob(t, s, func(q *request) {
		if boolean(q.chatCompletionReview(original, M{}, agent, decision, observations, nil), "valid") {
			t.Fatal("Single rendered page hid the incomplete draft")
		}
		full := previewSpec()
		slides := workflowRecords(full["slides"])
		full["slides"] = append(slides, M{"id": "third", "title": "Срок", "blocks": []M{{"type": "text", "text": "12 дней"}}})
		q.exec("UPDATE chat_context_items SET value=$2,revision=revision+1 WHERE id=$1", saved["id"], workflowJSON(full))
		if !boolean(q.chatCompletionReview(original, M{}, agent, decision, observations, nil), "valid") {
			t.Fatal("Complete saved draft was not visible to the review")
		}
	})
	if checks != 2 {
		t.Fatal("Missing completion checkpoints", checks)
	}
}
