//go:build live_llm

package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveMWSFilledCalloutUsesDeclaredOfficeFields(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	previous := chatContextFixture(t, s, "", "Сохрани три учебные страницы в стиле MWS для обсуждения, пока без файла.", false)
	principle := "Каждая команда ведёт свой участок работы и согласует изменения до передачи результата."
	var saved, before M
	policyJob(t, s, func(q *request) {
		skill := q.skillRead("mts-presentation")
		fonts := []M{}
		var logo, illustration string
		for _, file := range workflowRecords(skill["files"]) {
			switch file["path"] {
			case "assets/fonts/MTSSans-Regular.ttf", "assets/fonts/MTSSans-Bold.ttf":
				fonts = append(fonts, M{"file_id": file["id"]})
			case "assets/brand/mws-logo.png":
				logo = str(file, "id")
			case "assets/illustrations/cover.png":
				illustration = str(file, "id")
			}
		}
		if len(fonts) != 2 || logo == "" || illustration == "" {
			t.Fatal("Missing packaged resources")
		}
		slides := []M{}
		for i, title := range []string{"Учебная цель", "Подготовка материала", "Согласованные условия"} {
			blocks := []M{{"type": "text", "text": title, "x": .6, "y": .45, "w": 10.4, "h": .9, "font_size": 32, "bold": true}, {"type": "image", "file_id": logo, "x": 11.7, "y": .4, "w": .9, "h": .9}, {"type": "text", "text": "Проверка на 45 учебных ячейках в течение 12 дней.", "x": .6, "y": 1.8, "w": 6.5, "h": 1.4, "font_size": 20}}
			if i == 2 {
				blocks = append(blocks, M{"type": "image", "file_id": illustration, "x": 8, "y": 1.8, "w": 4.5, "h": 3.3}, M{"type": "text", "text": principle, "x": .6, "y": 5.6, "w": 12.1, "h": 1.2, "font_size": 20, "bold": true})
			}
			slides = append(slides, M{"id": fmt.Sprintf("neutral-%d", i+1), "title": title, "notes": "Показатели демонстрационные. " + principle, "blocks": blocks})
		}
		before = M{"filename": "neutral-callout.pptx", "theme": M{"font": "MTS Sans", "fonts": fonts, "background": "FFFFFF", "foreground": "000000", "accent": "FF0032", "muted": "EBEDF2", "min_font_size": 18, "image_fit": "contain"}, "slides": slides}
		env := M{"original": M{"id": previous["id"]}, "context": M{"_active_skills": []M{pick(skill, "id", "digest")}}}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Учебные условия", "value": before}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		saved = obj(obj(env, "context"), "tool_result")
	})
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer='Три учебные страницы сохранены в стиле MWS. Файл пока не создавался.' WHERE id=$1", previous["id"])
	j := &presentationJourney{t: t, s: s, session: str(previous, "session_id"), directory: root}
	after, failures := j.turn(presentationGoal{code: "Filled-callout", intent: "edit", targets: []int{3}, show: []int{3}}, M{"message": "На третьем слайде выдели согласованный принцип отдельной светло-серой плашкой с отступом вокруг текста. Содержание, выбранную иллюстрацию и логотип сохрани. Покажи только третий слайд, итоговый файл не создавай.", "intent": "edit", "target_slides": []int{3}})
	presentationWrite(filepath.Join(root, "filled-callout-result.json"), after)
	current := obj(after, "context")
	if len(failures) != 0 || current["id"] != saved["id"] || num(current, "revision") <= num(saved, "revision") {
		t.Fatal("Callout did not reach the requested preview", failures)
	}
	oldPages, pages := workflowRecords(before["slides"]), workflowRecords(obj(current, "value")["slides"])
	if len(pages) != 3 || hash(pages[0]) != hash(oldPages[0]) || hash(pages[1]) != hash(oldPages[1]) {
		t.Fatal("Unrequested pages changed")
	}
	found := false
	for _, block := range workflowRecords(pages[2]["blocks"]) {
		if block["type"] == "text" && strings.Contains(str(block, "text"), principle) {
			found = (block["fill"] == "EBEDF2" || block["fill"] == "E2E5EB" || block["fill"] == "DADDE2") && num(block, "padding") > 0
		}
	}
	if !found {
		t.Fatal("The real model did not use the declared filled/padded text block")
	}
}
