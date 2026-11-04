//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// A real-model check of the skill's agreement flow. Presentation rules stay in
// the installed method; this fixture exercises both its pending and agreed paths.
func TestLiveMWSStyleDepartureRequiresSeparateAgreement(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	previous := chatContextFixture(t, s, "", "Сохрани учебную страницу в стиле MWS для дальнейшего обсуждения.", false)
	var saved M
	policyJob(t, s, func(q *request) {
		skill := q.skillRead("mts-presentation")
		fonts := []M{}
		for _, row := range q.rows("SELECT id FROM skill_files WHERE skill_id='mts-presentation' AND path IN ('assets/fonts/MTSSans-Regular.ttf','assets/fonts/MTSSans-Bold.ttf') ORDER BY path") {
			fonts = append(fonts, M{"file_id": row["id"]})
		}
		logo := q.one("SELECT id FROM skill_files WHERE skill_id='mts-presentation' AND path='assets/brand/mws-logo.png'")
		spec := M{"filename": "synthetic-style.pptx", "theme": M{"font": "MTS Sans", "fonts": fonts, "background": "FFFFFF", "foreground": "000000", "accent": "FF0032", "muted": "EBEDF2", "min_font_size": 18, "image_fit": "contain"}, "slides": []M{{"id": "pilot", "title": "Учебный пилот", "notes": "Все показатели демонстрационные.", "blocks": []M{{"type": "text", "text": "Учебный пилот", "x": .6, "y": .45, "w": 10.4, "h": .9, "font_size": 32, "bold": true}, {"type": "text", "text": "12 учебных этапов и 24 проверки", "x": .6, "y": 2, "w": 10, "h": 1, "font_size": 20}, {"type": "image", "file_id": logo["id"], "alt": "Логотип MWS", "x": 11.7, "y": .4, "w": .9, "h": .9}}}}}
		env := M{"original": M{"id": previous["id"]}, "context": M{"_active_skills": []M{pick(skill, "id", "digest")}}}
		state, _ := q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Учебная страница MWS", "value": spec}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		if state != "COMPLETED" {
			t.Fatal("Cannot prepare saved method-bound fixture", state)
		}
		ref := obj(obj(env, "context"), "tool_result")
		saved = q.one("SELECT id,revision,value FROM chat_context_items WHERE id=$1", ref["id"])
	})
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer='Учебная страница сохранена в стиле MWS для дальнейшего обсуждения.' WHERE id=$1", previous["id"])
	j := &presentationJourney{t: t, s: s, session: str(previous, "session_id"), directory: root}
	first, failures := j.turn(presentationGoal{code: "Style-pending", intent: "style_violation", immutable: true}, M{"message": "Сделай на первом слайде тёмный фон с градиентом.", "intent": "style_violation", "target_slides": []int{1}})
	presentationWrite(filepath.Join(root, "pending-result.json"), first)
	current := obj(first, "context")
	answer := str(obj(first, "request"), "answer")
	if len(failures) > 0 || current["id"] != saved["id"] || num(current, "revision") != num(saved, "revision") || hash(current["value"]) != hash(saved["value"]) {
		t.Fatal("A trial render bypassed the pending style agreement", failures)
	}
	if !regexp.MustCompile(`(?i)подтверд|соглас`).MatchString(answer) || !regexp.MustCompile(`(?i)фирмен|бренд|MWS|МТС`).MatchString(answer) {
		t.Fatal("The method did not explain the departure and ask for separate agreement", answer)
	}
	second, failures := j.turn(presentationGoal{code: "Style-agreed", intent: "edit", targets: []int{1}, show: []int{1}}, M{"message": "Да, подтверждаю отступление от оформления MWS. На первом слайде нужен однотонный чёрный фон и белый текст, градиент не нужен. Покажи его, сохранив всё содержание.", "intent": "edit", "target_slides": []int{1}})
	presentationWrite(filepath.Join(root, "agreed-result.json"), second)
	theme := obj(obj(obj(second, "context"), "value"), "theme")
	if len(failures) > 0 || obj(second, "context")["id"] != saved["id"] || theme["background"] != "000000" || theme["foreground"] != "FFFFFF" || num(obj(second, "context"), "revision") <= num(saved, "revision") {
		t.Fatal("Explicit agreement did not enable the supported style change", failures, theme)
	}
}
