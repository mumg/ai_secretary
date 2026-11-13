package server

import (
	"strings"
	"testing"
)

func TestChatPromptModulesMatchExactlyOneRule(t *testing.T) {
	lines := strings.Split(chatToolPrompt+"\n"+chatStepPrompt, "\n")
	for _, module := range chatPromptModules {
		matches := 0
		for _, line := range lines {
			if strings.HasPrefix(line, module.prefix) {
				matches++
			}
		}
		if matches != 1 {
			t.Fatal("scenario rule prefix no longer identifies one prompt line", module.prefix, matches)
		}
	}
	if chatPipelinePrompt("planning") != chatPipelinePrompt("planning", nil) || !strings.Contains(chatPipelinePrompt("planning"), "Диагностика и ремонт:") {
		t.Fatal("a call without planning input lost scenario rules")
	}
}

func TestChatPromptSendsOnlyRelevantScenarioRules(t *testing.T) {
	plain := chatPipelinePrompt("planning", M{"user_request": "Найди письмо о вымышленном проекте"})
	full := chatPipelinePrompt("planning")
	if len(plain) >= len(full)*85/100 {
		t.Fatal("a plain request still receives most scenario rules", len(plain), len(full))
	}
	for _, rule := range []string{"Цель и разрешения:", "Безопасность исполнения:", "action=batch", "core.memory.*", "core.system.diagnose"} {
		if !strings.Contains(plain, rule) {
			t.Fatal("core rule or capability routing missing", rule)
		}
	}
	for _, rule := range []string{"Память:", "Диагностика и ремонт:", "Внешние страницы:", "При продолжении continuation"} {
		if strings.Contains(plain, rule) {
			t.Fatal("unrelated scenario rule sent", rule)
		}
	}
	cases := []struct {
		input M
		rule  string
	}{
		{M{"user_request": "Запомни правило округления"}, "Память:"},
		{M{"user_request": "Проверь", "observations": []M{{"tool_id": "core.memory.search"}}}, "Память:"},
		{M{"user_request": "Почему локальная модель не работает на GPU?"}, "Диагностика и ремонт:"},
		{M{"user_request": "Прочитай https://example.test/page"}, "Внешние страницы:"},
		{M{"user_request": "Продолжи", "continuation": M{"understanding": M{"goal": "Вымышленная цель"}}}, "При продолжении continuation"},
		{M{"user_request": "Покажи", "tools": []M{{"id": "synthetic:preview", "preview_format": "pages"}}}, "Запись core.chat_context.save хранит"},
		{M{"user_request": "Сделай", "user_updates": []M{{"text": "и объясни, почему назначена задача"}}}, "Анализ назначения:"},
	}
	for _, tc := range cases {
		if !strings.Contains(chatPipelinePrompt("execution", tc.input), tc.rule) {
			t.Fatal("scenario rule missing for its context", tc.rule, tc.input)
		}
	}
}

// A table asked for in chat stays in the answer: planning, the goal review
// and the completion review all treat an unrequested file as a changed result.
func TestChatTableRequestStaysInChatAnswer(t *testing.T) {
	planning := chatPipelinePrompt("planning", M{"user_request": "Собери сведения по вымышленным продуктам и сведи в таблицу"})
	if !strings.Contains(planning, "Markdown-таблицу в тексте ответа") || !strings.Contains(planning, "Файл создавай, только если пользователь его назвал") {
		t.Fatal("planning does not keep a requested table in the chat answer")
	}
	if !strings.Contains(chatGoalReviewPrompt, "понимание с созданием файла вместо ответа в чате — faithful=false") {
		t.Fatal("goal review accepts an unrequested file format")
	}
	if !strings.Contains(chatCompletionReviewPrompt, "ссылка на созданный файл их не заменяет") {
		t.Fatal("completion review accepts a file link instead of the requested table")
	}
}

// A request to analyze indexed documents again is an application change the
// user can grant explicitly; the review sees it in the permission catalog.
func TestChatPermissionCatalogNamesKnowledgeReanalysis(t *testing.T) {
	for _, permission := range chatPermissionCatalog() {
		if permission["flag"] == "app_admin" && strings.Contains(str(permission, "grants"), "повторно проанализировать документы или папки базы знаний") {
			return
		}
	}
	t.Fatal("app_admin does not name knowledge reanalysis")
}

// A reanalysis chat promised "documents analyzed" and polled the list until the
// repetition guard paused it; queued background work completes after the answer.
func TestChatQueuedBackgroundWorkIsNotAwaited(t *testing.T) {
	planning := chatPipelinePrompt("planning", M{"user_request": "Повторно проанализируй документы вымышленной папки"})
	if !strings.Contains(planning, "не обещай в нём завершения фоновой обработки, не жди её и не опрашивай статус повторно") {
		t.Fatal("planning waits for queued background work")
	}
	if !strings.Contains(chatBatchVerificationPrompt, "требует исправить ожидаемый результат шага, а не повторных опросов статуса") {
		t.Fatal("verification does not redirect a queued result to a corrected step")
	}
}
