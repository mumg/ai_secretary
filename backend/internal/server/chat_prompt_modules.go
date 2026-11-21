package server

import "strings"

// Scenario rules of the planner prompt are sent only when the planning input
// shows their scenario. A routing line in the core keeps every capability
// discoverable; its detailed rules follow once the request, the context or an
// already used tool points to it. Without an input every rule is included.
type chatPromptModule struct {
	prefix string
	when   func(M, string) bool
}

const chatPromptRouting = "Специальные сценарии (подробные правила подключаются по контексту): запомнить правило поведения AI с его назначением — core.ai_instructions.append; запомнить, найти или забыть сведения — core.memory.*; почему назначена задача или поручение — core.assignments.explain; неисправность и ремонт компонентов — core.system.diagnose и инструменты обслуживания; состав установленных возможностей, плагинов и навыков — core.application.capabilities; содержимое внешней страницы по URL — инструмент чтения подключения через core.tools.search."

var chatPromptModules = []chatPromptModule{
	{"Внешние страницы:", func(_ M, text string) bool {
		return chatPromptMentions(text, "http://", "https://", "www.")
	}},
	{"В object_context результата встречи", func(input M, _ string) bool {
		return strings.Contains(str(obj(input, "object_context"), "type"), "meeting")
	}},
	{"Вложения:", func(input M, _ string) bool {
		return len(workflowRecords(input["attached_files"])) > 0 || len(workflowRecords(input["files"])) > 0
	}},
	{"Исходник предпросмотра:", func(input M, _ string) bool {
		return chatPromptPresent(input["current_previews"])
	}},
	{"Память:", func(input M, text string) bool {
		return chatPromptUsesTool(input, "core.memory.") || chatPromptUsesTool(input, "core.ai_instructions.") || chatPromptMentions(text, "инструкции ai", "инструкций ai", "ai instructions", "запомн", "забуд", "забыть", "забудь", "памят", "remember", "forget", "memory", "记住", "忘记")
	}},
	{"Возможности приложения:", func(input M, text string) bool {
		return chatPromptUsesTool(input, "core.application.capabilities") || chatPromptMentions(text, "возможност", "умеешь", "можешь", "плагин", "навык", "подключен", "интеграц", "установлен", "capabilit", "plugin", "skill", "integration", "installed", "功能", "插件", "技能")
	}},
	{"Анализ назначения:", func(input M, text string) bool {
		return chatPromptUsesTool(input, "core.assignments.explain") || chatPromptMentions(text, "назнач", "assign", "分配")
	}},
	{"Диагностика и ремонт:", func(input M, text string) bool {
		return chatPromptUsesTool(input, "core.system.diagnose") || chatPromptUsesTool(input, "core.local_models.") || chatPromptMentions(text, "не работает", "неисправ", "диагност", "сбой", "почини", "восстанов", "перезапус", "gpu", "видеокарт", "diagnos", "broken", "repair", "restart", "not working", "故障", "修复")
	}},
	{"Рабочий черновик, сохранённый пользовательский файл", func(input M, _ string) bool {
		if chatPromptPresent(input["current_previews"]) {
			return true
		}
		for _, tool := range workflowRecords(input["tools"]) {
			if str(tool, "preview_format") != "" {
				return true
			}
		}
		return false
	}},
	{"input.artifacts — словарь", func(input M, _ string) bool {
		return chatPromptPresent(input["artifacts"]) || chatPromptPresent(input["step_artifacts"])
	}},
	{"При продолжении continuation", func(input M, _ string) bool {
		return chatPromptPresent(input["continuation"])
	}},
	{"skill_resources содержит", func(input M, _ string) bool {
		return chatPromptPresent(input["skill_resources"]) || chatPromptPresent(input["skill_resource_refs"])
	}},
}

func chatPromptPresent(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case []M:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	case M:
		return len(v) > 0
	}
	return true
}

func chatPromptMentions(text string, words ...string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// A rule follows a tool the model has already loaded or used in this task.
func chatPromptUsesTool(input M, prefix string) bool {
	for _, key := range []string{"preferred_tool_ids"} {
		for _, id := range stringsArray(input[key]) {
			if strings.HasPrefix(id, prefix) {
				return true
			}
		}
	}
	for _, observation := range workflowRecords(input["observations"]) {
		if strings.HasPrefix(str(observation, "tool_id"), prefix) {
			return true
		}
	}
	return false
}

// chatPromptScenarioText is the user's own wording of the task: the request,
// its clarifications and the accepted goal, never tool output or sources.
func chatPromptScenarioText(input M) string {
	parts := []string{str(input, "user_request"), str(obj(input, "understanding"), "goal")}
	for _, update := range workflowRecords(input["user_updates"]) {
		parts = append(parts, str(update, "text"))
	}
	if continuation := obj(input, "continuation"); len(continuation) > 0 {
		parts = append(parts, str(obj(continuation, "understanding"), "goal"))
	}
	return strings.ToLower(strings.Join(parts, "\n"))
}

func chatSelectPromptLines(prompt string, input M) string {
	if input == nil {
		return prompt
	}
	text := chatPromptScenarioText(input)
	lines := strings.Split(prompt, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		keep := true
		for _, module := range chatPromptModules {
			if strings.HasPrefix(line, module.prefix) {
				keep = module.when(input, text)
				break
			}
		}
		if keep {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// chatPlannerRules are the shared planner instructions for one decision.
func chatPlannerRules(input M) string {
	tool := chatSelectPromptLines(chatToolPrompt, input)
	if input != nil {
		tool += "\n" + chatPromptRouting
	}
	return tool + "\n" + chatSkillPreparationPrompt + "\n" + chatContextPreparationPrompt + "\n" + chatSelectPromptLines(chatStepPrompt, input)
}
