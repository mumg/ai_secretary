package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (q *request) chatDecisionProgress(original, agent M, phase string) string {
	if phase == "interpret" {
		return q.contactText("Разбираю новое поручение: ", "Interpreting the new request: ", "正在理解新请求：") + bounded(str(original, "query"), 240)
	}
	if phase == "revise" {
		updates := workflowRecords(original["user_updates"])
		if len(updates) > 0 {
			return q.contactText("Учитываю уточнение: ", "Applying the clarification: ", "正在应用补充说明：") + bounded(str(updates[len(updates)-1], "text"), 240)
		}
	}
	if problem := str(agent, "last_problem"); problem != "" {
		if problem == chatRejectedReadBatchProblem {
			return q.contactText("Готовлю шаг: ", "Preparing the step: ", "正在准备步骤：") + bounded(str(agent, "current_step"), 240)
		}
		if problem == q.chatToolSearchNoNewProblem() {
			return q.contactText("Поиск завершён. Готовлю следующий шаг: ", "Search complete. Preparing the next step: ", "搜索完成。正在准备下一步：") + bounded(str(agent, "current_step"), 240)
		}
		return q.contactText("Исправляю выполнение: ", "Correcting execution: ", "正在修正执行：") + bounded(problem, 400)
	}
	goal := bounded(str(obj(agent, "understanding"), "goal"), 220)
	if result := str(agent, "last_result"); result != "" {
		return result + "\n" + q.contactText("Проверяю, достаточно ли данных для: ", "Checking whether the data is sufficient for: ", "正在检查数据是否足以完成：") + goal
	}
	return q.contactText("Готовлю шаг: ", "Preparing the step: ", "正在准备步骤：") + bounded(str(agent, "current_step"), 240)
}

// Only complete public fields at the JSON root are eligible for live preview.
// Nested tool arguments and partial JSON are never shown as reasoning/progress.
func chatPublicDecisionProgress(text string) string {
	decoder := json.NewDecoder(strings.NewReader(text))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ""
	}
	current := ""
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			break
		}
		var raw json.RawMessage
		if decoder.Decode(&raw) != nil {
			break
		}
		if key == "summary" || key == "current_step" {
			var value string
			if json.Unmarshal(raw, &value) == nil && strings.TrimSpace(value) != "" {
				current = bounded(value, 500)
				if key == "summary" {
					return current
				}
			}
		}
	}
	return current
}

func (q *request) chatToolProgress(tool, args M, observations []M) string {
	name := str(tool, "name")
	details := []string{}
	if query := str(args, "query"); query != "" {
		for _, candidate := range q.toolCatalog() {
			if candidate["id"] == query {
				query = str(candidate, "name")
				break
			}
		}
		details = append(details, bounded(query, 180))
	}
	for _, key := range []string{"title", "subject"} {
		if value := str(args, key); value != "" {
			details = append(details, bounded(value, 140))
		}
	}
	for _, key := range []string{"emails", "to", "attendees"} {
		if values := stringsArray(args[key]); len(values) > 0 {
			details = append(details, q.contactText("Участников: ", "Participants: ", "参与者：")+fmt.Sprint(len(values)))
		}
	}
	if start, a := time.Parse(time.RFC3339, str(args, "start")); a == nil {
		if end, b := time.Parse(time.RFC3339, str(args, "end")); b == nil {
			location := q.now().Location()
			details = append(details, start.In(location).Format("02.01 15:04")+" — "+end.In(location).Format("02.01 15:04")+" ("+location.String()+")")
		}
	}
	if minutes := int(num(args, "duration_minutes")); minutes > 0 {
		details = append(details, fmt.Sprint(minutes)+q.contactText(" мин", " min", " 分钟"))
	}
	if statuses := stringsArray(args["statuses"]); len(statuses) > 0 {
		details = append(details, strings.Join(statuses, " | "))
	}
	if windows := workflowRecords(args["windows"]); len(windows) > 0 {
		details = append(details, q.contactText("Окон поиска: ", "Search windows: ", "搜索时段：")+fmt.Sprint(len(windows)))
	}
	if id := str(args, "run_id"); id != "" {
		for _, observation := range observations {
			if observation["run_id"] == id && str(observation, "name") != "" {
				details = append(details, str(observation, "name"))
				break
			}
		}
		if num(args, "offset") > 0 {
			details = append(details, q.contactText("следующая часть", "next page", "下一部分"))
		}
	}
	if len(details) > 0 {
		return name + " — " + strings.Join(details, "; ")
	}
	return name
}

func (q *request) chatCallProgress(call M, catalog, observations []M) string {
	for _, tool := range catalog {
		if tool["id"] == call["tool_id"] {
			return q.chatToolProgress(tool, obj(call, "arguments"), observations)
		}
	}
	return q.contactText("Проверяю доступность запрошенного действия", "Checking the requested action is available", "正在检查请求的操作是否可用")
}

func (q *request) chatResultProgress(frame M, value any, state string) string {
	name := str(frame, "progress")
	if name == "" {
		name = str(frame, "name")
	}
	if name == "" {
		for _, tool := range q.toolCatalog() {
			if tool["id"] == frame["tool_id"] {
				name = str(tool, "name")
				break
			}
		}
	}
	if state != "COMPLETED" {
		return q.contactText("Шаг остановлен: ", "Step stopped: ", "步骤已停止：") + name
	}
	result := obj(M{"result": value}, "result")
	for _, key := range []string{"slots", "items", "participants", "replies"} {
		if rows, exists := result[key]; exists {
			count := len(workflowRecords(rows))
			labels := map[string]string{"slots": q.contactText("Окон", "Windows", "时段"), "items": q.contactText("Записей", "Records", "记录"), "participants": q.contactText("Участников", "Participants", "参与者"), "replies": q.contactText("Ответов", "Replies", "回复")}
			name += ". " + labels[key] + ": " + fmt.Sprint(count)
			break
		}
	}
	if complete, known := result["complete"].(bool); known && !complete {
		name += q.contactText(". Данные неполные", ". Data is incomplete", "。数据不完整")
	}
	return q.contactText("Получен результат: ", "Result received: ", "已收到结果：") + name
}
