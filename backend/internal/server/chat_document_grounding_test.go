package server

import (
	"strings"
	"testing"
)

// The model is a controlled verifier here: this checks the evidence and draft
// that reach both reviews, not the accuracy of a particular external LLM.
func TestDocumentReviewsRetainPrimarySourceDespiteLossySummary(t *testing.T) {
	s := testServer(t)
	source := "Архитектор рекомендует обратиться к сетевой команде. Руководитель отметил необходимость защиты оборудования. Ответственные и сроки не назначены."
	bad := "Архитектор свяжется с сетевой командой. Руководитель обязан обеспечить защиту оборудования."
	good := "Рекомендовано обратиться к сетевой команде и проработать защиту оборудования. Ответственные и сроки не назначены."
	original := M{"query": "Подготовь презентацию по обсуждению", "object_context": M{"type": "result", "data": M{"summary": bad, "source": M{"body": source}}}}
	tool := M{"id": "synthetic_office:create_pptx", "binary_output": true}
	args := M{"slides": []M{{"blocks": []M{{"type": "text", "text": bad}}}}}
	checks := 0
	verify := func(input M) bool {
		checks++
		if str(obj(obj(obj(input, "object_context"), "data"), "source"), "body") != source {
			t.Error("Document review lost primary evidence and trusted the lossy summary")
		}
		return !strings.Contains(string(workflowJSON(input)), `"text":"`+bad+`"`)
	}
	chatWorkflowModel(t, s, func(M) any { return M{} }, func(input M) any {
		return M{"allowed": verify(input), "require_review": false, "reason": "Сохранить рекомендацию без назначения ответственного."}
	}, nil, func(input M) any {
		return M{"valid": verify(input), "issues": []string{"Проверить статус рекомендации."}}
	})
	policyJob(t, s, func(q *request) {
		if boolean(q.chatToolPolicy(original, M{}, tool, args, nil), "allowed") {
			t.Error("Unfounded assignment passed preflight")
		}
		args = M{"slides": []M{{"blocks": []M{{"type": "text", "text": good}}}}}
		if !boolean(q.chatToolPolicy(original, M{}, tool, args, nil), "allowed") {
			t.Error("Corrected recommendation was not accepted")
		}
		obs := []M{{"tool_id": tool["id"], "arguments": args, "status": "COMPLETED", "result": M{"download_url": "/api/v1/files/11111111-2222-4333-8444-555555555555/download"}}}
		decision := M{"answer": "Презентация подготовлена.", "completion": M{"status": "achieved", "basis": "Файл сохранён."}}
		if !boolean(q.chatCompletionReview(original, M{}, M{}, decision, obs, []M{tool}), "valid") {
			t.Error("Corrected artifact lost its evidence at completion")
		}
		if obj(obj(q.chatModelObjectContext(original["object_context"]), "data"), "source")["body"] != nil {
			t.Error("Ordinary planning unnecessarily repeats the transcript")
		}
	})
	if checks != 3 {
		t.Fatal("Missing document reviews", checks)
	}
}
