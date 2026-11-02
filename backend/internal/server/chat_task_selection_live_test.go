//go:build live_llm

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatDiscussionClarifiesUnfinishedPage(t *testing.T) {
	s := livePreviewServer(t)
	liveLLMWireTrace(t, s)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	seed := chatContextFixture(t, s, "", "Подготовь учебную презентацию MWS. Сначала согласуем титульную страницу, файл пока не создавай.", true)
	policyJob(t, s, func(q *request) {
		loaded := q.skillRead("mts-presentation")
		slides := []M{}
		for _, title := range []string{"Обзор учебного проекта", "Текущие условия", "Целевая схема", "Среда выполнения"} {
			slides = append(slides, M{"id": newID(), "title": title, "notes": "Возможности: запуск, восстановление, балансировка. Технологический стек: Docker, Kubernetes, Helm, Argo CD, Prometheus, Grafana.", "blocks": []M{}})
		}
		env := M{"original": M{"id": seed["id"]}, "context": M{"_active_skills": []M{pick(loaded, "id", "digest")}}}
		q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Учебная презентация", "value": M{"filename": "neutral-discussion.pptx", "slides": slides}}}, env, M{}, M{"object_type": "chat", "mode": "live"})
		q.exec("UPDATE chat_requests SET answer='Четвёртая страница показана: список возможностей и таблица технологического стека размещены на слайде.' WHERE id=$1", seed["id"])
	})
	j := &presentationJourney{t: t, s: s, session: str(seed, "session_id"), directory: root}
	queries := []string{
		"Почему для слайда 4 «Среда выполнения» выбран такой макет? Только объясни, ничего не меняй и заново не показывай.",
		"На показанном изображении слайда 4 был только заголовок, без списка и таблицы. Поясни, пожалуйста, почему он пока пустой: ты описал уже выполненный макет или только будущую компоновку? Ничего не меняй и не показывай заново.",
	}
	for i, query := range queries {
		snapshot, failures := j.turn(presentationGoal{code: "B-design", intent: "discuss", immutable: true}, M{"message": query, "intent": "discuss", "target_slides": []int{4}})
		presentationWrite(filepath.Join(root, "discussion-"+string(rune('1'+i))+".json"), snapshot)
		if len(failures) > 0 {
			t.Fatal("Discussion modified the draft or failed", failures)
		}
		answer := strings.ToLower(str(obj(snapshot, "request"), "answer"))
		if !strings.Contains(answer, "замет") || !(strings.Contains(answer, "не оформ") || strings.Contains(answer, "не заверш") || strings.Contains(answer, "незаверш") || strings.Contains(answer, "ещё не") || strings.Contains(answer, "пуст")) {
			t.Error("Answer did not identify the unfinished page", answer)
		}
	}
}
