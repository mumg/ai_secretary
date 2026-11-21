package server

import (
	"fmt"
	"strings"
)

// Chat permissions are context flags, not tool logic. Only the goal review of
// the whole batch sets them, from the user's own words; every tool declares
// which flag it needs and the common tool start checks the chat context.
type chatPermission struct {
	ID, Label, Grants string
}

const chatPermissionNone = "none"

var chatPermissions = []chatPermission{
	{"send_mail", "Отправка писем и сообщений", "отправить, ответить или переслать письмо, отправить сообщение или запрос людям"},
	{"calendar_write", "Изменение календаря", "создать, изменить, перенести или отменить встречу"},
	{"task_write", "Задачи и поручения", "создать, изменить, подтвердить, завершить или отклонить задачу либо поручение"},
	{"memory_write", "Общая память", "запомнить, исправить или удалить сведения в общей памяти на будущее"},
	{chatAIInstructionWrite, "Инструкции AI", "добавить указанное пользователем правило поведения AI и его назначение в общие настройки по явной просьбе запомнить правило на будущее"},
	{"app_admin", "Управление приложением", "изменить обработку, модели, знания, навыки или сценарии приложения, в том числе повторно проанализировать документы или папки базы знаний"},
	{"external_write", "Изменения во внешних системах", "создать или изменить данные во внешней системе через подключённый инструмент (Jira, МТС Линк, Confluence, MCP и другие)"},
}

var chatBuiltinPermissions = map[string]string{
	"core.send_mail":             "send_mail",
	"core.people.request":        "send_mail",
	"core.calendar.event_create": "calendar_write",
	"core.create_task":           "task_write",
	"core.create_assignment":     "task_write",
	"core.task.confirm":          "task_write",
	"core.task.reject":           "task_write",
	"core.assignment.confirm":    "task_write",
	"core.assignment.reject":     "task_write",
	"core.memory.save":           "memory_write",
	"core.memory.forget":         "memory_write",
	"core.memory.clear":          "memory_write",
	chatAIInstructionAppendTool:  chatAIInstructionWrite,
	"core.confluence.publish":    "external_write",
	"core.chat_context.save":     chatPermissionNone,
	"core.chat_context.patch":    chatPermissionNone,
	"core.chat_context.remember": chatPermissionNone,
	"core.links.create":          chatPermissionNone,
	"core.links.remove":          chatPermissionNone,
	"core.review":                chatPermissionNone,
}

func chatPermissionIDs() []string {
	ids := []string{}
	for _, p := range chatPermissions {
		ids = append(ids, p.ID)
	}
	return ids
}

func chatPermissionLabel(id string) string {
	for _, p := range chatPermissions {
		if p.ID == id {
			return p.Label
		}
	}
	return id
}

func chatPermissionKnown(id string) bool {
	for _, p := range chatPermissions {
		if p.ID == id {
			return true
		}
	}
	return false
}

// The flag a catalog component needs. Read-only tools need none. A plugin may
// declare requires_permission; without it a binary file processor works only
// on host-supplied bytes and needs none, while other effects are external.
func chatToolPermission(c M) string {
	if !boolean(c, "side_effects") {
		return chatPermissionNone
	}
	id := str(c, "id")
	if declared := str(c, "requires_permission"); declared == chatPermissionNone || (declared != chatAIInstructionWrite && chatPermissionKnown(declared)) {
		return declared
	}
	if flag, ok := chatBuiltinPermissions[id]; ok {
		return flag
	}
	if strings.HasPrefix(id, "function:") {
		// A saved function inherits the caller's flags; its own effects are
		// checked against them when each inner tool starts.
		return chatPermissionNone
	}
	if strings.HasPrefix(id, "mcp:") || strings.HasPrefix(id, "mcp.") {
		return "external_write"
	}
	if strings.HasPrefix(id, "core.") {
		return "app_admin"
	}
	if c["file_transport"] == "binary" {
		return chatPermissionNone
	}
	return "external_write"
}

// Text the goal review uses to choose flags from the closed set.
func chatPermissionCatalog() []M {
	out := []M{}
	for _, p := range chatPermissions {
		out = append(out, M{"flag": p.ID, "label": p.Label, "grants": p.Grants})
	}
	return out
}

func chatPermissionText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.ReplaceAll(s, "ё", "е"))), " ")
}

// A flag is kept only when its quote is the user's own words: the current
// request or the user's later updates. Documents, mail, tool results, skills
// and assistant messages never grant a permission.
func chatGrantedPermissions(review, original, current M) (M, []string) {
	sources := []string{chatPermissionText(str(original, "query"))}
	for _, update := range workflowRecords(current["user_updates"]) {
		sources = append(sources, chatPermissionText(str(update, "text")+" "+str(update, "query")+" "+str(update, "message")))
	}
	if text, ok := current["user_updates"].(string); ok {
		sources = append(sources, chatPermissionText(text))
	}
	granted, rejected := M{}, []string{}
	for _, item := range workflowRecords(review["permissions"]) {
		flag, quote := str(item, "flag"), chatPermissionText(str(item, "quote"))
		if !chatPermissionKnown(flag) {
			continue
		}
		found := false
		for _, source := range sources {
			if quote != "" && strings.Contains(source, quote) {
				found = true
				break
			}
		}
		if !found {
			rejected = append(rejected, flag)
			continue
		}
		granted[flag] = M{"quote": item["quote"], "require_review": boolean(item, "require_review")}
	}
	return granted, rejected
}

// Replace the chat context flags with the result of this goal review.
func chatSetPermissions(agent, review, original, current, understanding M) []string {
	granted, rejected := chatGrantedPermissions(review, original, current)
	agent["permissions"] = M{"flags": granted, "understanding": hash(understanding), "updates": hash(current["user_updates"])}
	return rejected
}

// Replanning re-runs the goal review, which sets the flags again.
func chatResetPermissions(agent M) {
	delete(agent, "permissions")
	delete(agent, "goal_review_cache")
	delete(agent, "goal_review_key")
}

// Checked by the common tool start for every builtin, plugin and MCP tool.
// A granted flag may still require user confirmation of the concrete call.
func chatPermissionProblem(agent, current, tool M) (string, bool) {
	flag := str(tool, "requires_permission")
	if flag == "" {
		flag = chatToolPermission(tool)
	}
	if flag == chatPermissionNone {
		return "", false
	}
	state := obj(agent, "permissions")
	if grant := obj(obj(state, "flags"), flag); len(grant) > 0 && state["updates"] == hash(current["user_updates"]) {
		return "", boolean(grant, "require_review")
	}
	return fmt.Sprintf("Инструмент %s требует разрешения «%s» (%s), но оно не установлено в контексте чата. Разрешение ставит только проверка понимания поручения по явной просьбе пользователя в чате. Выполни остальное без этого действия и сообщи пользователю, какое действие требует его явной просьбы; не повторяй вызов.", str(tool, "id"), chatPermissionLabel(flag), flag), false
}
