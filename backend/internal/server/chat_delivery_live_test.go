//go:build live_llm

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatEditKeepsNewestSavedPageContext(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	var expected M
	check(json.Unmarshal(must(os.ReadFile("../../../tests/plans/presentations.expected.json")), &expected))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	seed := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подготовим презентацию в стиле МТС/MWS по этому материалу:\n\n" + str(expected, "source")}, 202).(map[string]any))
	var saved M
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("mts-presentation")
		fonts := []M{}
		for _, file := range workflowRecords(loaded["files"]) {
			if file["path"] == "assets/fonts/MTSSans-Regular.ttf" || file["path"] == "assets/fonts/MTSSans-Bold.ttf" {
				fonts = append(fonts, M{"file_id": file["id"]})
			}
		}
		if len(fonts) != 2 {
			t.Fatal("Missing packaged fonts")
		}
		slides := []M{}
		for index, source := range workflowRecords(expected["slides"]) {
			slides = append(slides, M{"id": fmt.Sprintf("topic-%d", index+1), "title": source["title"], "notes": source["source"], "blocks": []M{}})
		}
		value := M{"filename": "saved-context-edit.pptx", "theme": M{"font": "MTS Sans", "fonts": fonts, "foreground": "000000", "background": "FFFFFF", "accent": "FF0032", "muted": "EBEDF2"}, "slides": slides}
		env := M{"original": M{"id": seed["id"]}, "context": M{"_active_skills": []M{pick(loaded, "id", "digest")}}}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Учебная ИТ-платформа", "summary": "Все десять тем сохранены в заметках, основной текст ещё не оформлен", "value": value}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		saved = obj(obj(env, "context"), "tool_result")
		saved["fixture_value"] = value
		q.exec("UPDATE chat_requests SET status='COMPLETED',answer='Все десять тем сохранены в заметках рабочего макета; оформление ещё не выполнено.' WHERE id=$1", seed["id"])
	})
	row := livePreviewTurn(t, s, str(session, "id"), "Дизайн слайда 6 не подходит: после заголовка пусто, и не видно, как работает AI-подсистема. Переделай только этот слайд, сохрани все исходные факты и покажи обновлённый слайд 6. Файл пока не собирай.")
	livePreviewArtifacts(t, s, "saved-edit")
	previews, files := livePreviewCounts(t, s)
	policyJob(t, s, func(q *request) {
		after := q.chatContextRecord(str(saved, "id"), str(session, "id"), false)
		beforePages, afterPages := workflowRecords(obj(saved, "fixture_value")["slides"]), workflowRecords(obj(after, "value")["slides"])
		if len(afterPages) != 10 || previews != 1 || files != 0 {
			t.Fatal("Edit lost structure, repeated the preview or built a file", len(afterPages), previews, files)
		}
		for index, page := range beforePages {
			if index != 5 && hash(page) != hash(afterPages[index]) {
				t.Errorf("Unrequested page %d changed", index+1)
			}
		}
		if len(workflowRecords(afterPages[5]["blocks"])) == 0 || !strings.Contains(str(afterPages[5], "notes"), str(beforePages[5], "notes")) {
			t.Error("The actual edited page lost its source or still has no visible body")
		}
		presentationWrite(filepath.Join(root, "saved-edit-result.json"), M{"request": pick(row, "query", "answer", "status"), "revision": after["revision"], "value": after["value"], "previews": previews, "files": files})
	})
}

func TestLiveChatPreviewCompletionBoundary(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	check(os.MkdirAll(root, 0700))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	row := livePreviewTurn(t, s, str(session, "id"), "Подготовь один слайд в стиле МТС/MWS по навыку mts-presentation: заголовок «Учебный пилот», подзаголовок «Проверка подготовки отчёта», условия — 12 этапов и срок 8 дней. Сохрани эти данные в заметках. Покажи только этот слайд и дождись моих правок. Итоговый файл пока не создавай.")
	livePreviewArtifacts(t, s, "delivery")
	previews, files := livePreviewCounts(t, s)
	presentationWrite(filepath.Join(root, "delivery-result.json"), M{"request": pick(row, "query", "answer", "status"), "previews": previews, "files": files})
	policyJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) n FROM chat_preview_pages WHERE preview_id IN (SELECT id FROM chat_previews WHERE request_id=$1)", row["id"]), "n") != 1 || files != 0 {
			t.Fatal("Preview was repeated or a final file was assembled")
		}
		if num(q.wfOne("SELECT count(*) n FROM wf_steps WHERE (output #> '{context,tool_agent}') ? 'delivery_checked'"), "n") == 0 {
			t.Fatal("Completed preview bypassed the delivery checkpoint")
		}
	})
}

func TestLiveChatLayoutCorrectionReachesPreview(t *testing.T) {
	s := livePreviewServer(t)
	liveLLMWireTrace(t, s)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	var expected M
	check(json.Unmarshal(must(os.ReadFile("../../../tests/plans/presentations.expected.json")), &expected))
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	seed := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Подготовь презентацию МТС/MWS по этому материалу, пока без файла:\n\n" + str(expected, "source")}, 202).(map[string]any))
	var saved, before M
	var logoID, iconID string
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("mts-presentation")
		fonts := []M{}
		for _, file := range workflowRecords(loaded["files"]) {
			switch file["path"] {
			case "assets/fonts/MTSSans-Regular.ttf", "assets/fonts/MTSSans-Bold.ttf":
				fonts = append(fonts, M{"file_id": file["id"]})
			case "assets/brand/mws-logo.png":
				logoID = str(file, "id")
			case "assets/icons/warning-triangle.png":
				iconID = str(file, "id")
			}
		}
		if len(fonts) != 2 || logoID == "" || iconID == "" {
			t.Fatal("Missing packaged resources")
		}
		slides := []M{}
		for index, source := range workflowRecords(expected["slides"]) {
			slides = append(slides, M{"id": fmt.Sprintf("topic-%d", index+1), "title": source["title"], "notes": source["source"], "blocks": []M{}})
		}
		slides[1]["blocks"] = []M{
			{"type": "text", "text": slides[1]["title"], "x": .5, "y": .55, "w": 11, "h": .8, "font_size": 28, "bold": true},
			{"type": "image", "file_id": logoID, "alt": "Логотип MWS", "x": 12.4, "y": .15, "w": .5, "h": .5},
			{"type": "image", "file_id": iconID, "alt": "Предупреждение", "x": 12.25, "y": .42, "w": .6, "h": .6},
			{"type": "text", "text": "Основные проблемы традиционной архитектуры", "x": .5, "y": 1.5, "w": 12, "h": .5, "font_size": 20, "bold": true},
			{"type": "bullets", "items": []string{"Монолитные приложения ограничивают независимое развитие компонентов", "Внедрение новых функций требует длительного тестирования", "Масштабирование отдельных подсистем затруднено", "Отказы одного компонента могут влиять на всю систему", "Интеграции между приложениями становятся сложнее"}, "x": .5, "y": 2.1, "w": 12, "h": 2.2, "font_size": 18},
			{"type": "text", "text": "Текущие показатели", "x": .5, "y": 4.5, "w": 12, "h": .5, "font_size": 20, "bold": true},
			{"type": "bullets", "items": []string{"Среднее время выпуска релиза — 14 дней", "Среднее время восстановления после сбоя — 4 часа", "Доступность сервисов — 99,5%", "Покрытие мониторингом — 68%"}, "x": .5, "y": 5.1, "w": 12, "h": 1.5, "font_size": 18},
		}
		before = M{"filename": "layout-correction.pptx", "theme": M{"font": "MTS Sans", "fonts": fonts, "foreground": "000000", "background": "FFFFFF", "accent": "FF0032", "muted": "EBEDF2"}, "slides": slides}
		env := M{"original": M{"id": seed["id"]}, "context": M{"_active_skills": []M{pick(loaded, "id", "digest")}}}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Учебная ИТ-платформа", "value": before}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		saved = obj(obj(env, "context"), "tool_result")
		q.exec("UPDATE chat_requests SET status='COMPLETED',answer='Слайд 2 показан с логотипом и контурной иконкой. Файл не создавался.' WHERE id=$1", seed["id"])
	})
	j := &presentationJourney{t: t, s: s, session: str(session, "id"), directory: root}
	snapshot, failures := j.turn(presentationGoal{code: "Layout-correction", intent: "edit", targets: []int{2}, show: []int{2}}, M{"message": "Отступ заголовка теперь подходит, но контурная иконка справа налезает на логотип MWS. Размести их раздельно, чтобы они не пересекались. Текст и показатели сохрани. Покажи только слайд 2, файл пока не нужен.", "intent": "edit", "target_slides": []int{2}})
	presentationWrite(filepath.Join(root, "layout-correction-result.json"), snapshot)
	if len(failures) > 0 {
		t.Fatal("The requested correction failed", failures)
	}
	previewPages := workflowRecords(snapshot["pages"])
	if len(previewPages) != 1 || num(previewPages[0], "slide") != 2 {
		t.Fatal("The correction did not show exactly page 2", previewPages)
	}
	previews, files := livePreviewCounts(t, s)
	policyJob(t, s, func(q *request) {
		after := q.chatContextRecord(str(saved, "id"), str(session, "id"), false)
		oldPages, pages := workflowRecords(before["slides"]), workflowRecords(obj(after, "value")["slides"])
		if len(pages) != 10 || previews != 1 || files != 0 || num(after, "revision") > num(saved, "revision")+2 {
			t.Fatal("Correction repeated saves, lost pages, repeated previews or built a file", after["revision"], previews, files)
		}
		for index, page := range oldPages {
			if index != 1 && hash(page) != hash(pages[index]) {
				t.Errorf("Unrequested page %d changed", index+1)
			}
		}
		oldBody, newBody := []M{}, []M{}
		for _, block := range workflowRecords(oldPages[1]["blocks"]) {
			if block["type"] != "image" {
				oldBody = append(oldBody, block)
			}
		}
		for _, block := range workflowRecords(pages[1]["blocks"]) {
			if block["type"] != "image" {
				newBody = append(newBody, block)
			}
		}
		if hash(oldBody) != hash(newBody) {
			t.Error("Unrequested text or metrics changed")
		}
		var logo, icon M
		for _, block := range workflowRecords(pages[1]["blocks"]) {
			if block["file_id"] == logoID {
				logo = block
			}
			if block["file_id"] == iconID {
				icon = block
			}
		}
		if len(logo) == 0 || len(icon) == 0 || num(logo, "w") != num(logo, "h") {
			t.Fatal("The correction removed or distorted brand graphics", logo, icon)
		}
		separate := num(icon, "x")+num(icon, "w")+.05 <= num(logo, "x") || num(logo, "x")+num(logo, "w")+.05 <= num(icon, "x") || num(icon, "y")+num(icon, "h")+.05 <= num(logo, "y") || num(logo, "y")+num(logo, "h")+.05 <= num(icon, "y")
		if !separate || str(pages[1], "notes") != str(oldPages[1], "notes") {
			t.Fatal("The requested separation or source preservation failed")
		}
	})
}
