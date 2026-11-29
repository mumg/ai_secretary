package server

import "strings"

const toolNotReachable = "not_reachable"

const chatSourceAvailabilityPrompt = "Если source_availability содержит выбор without_fresh_data, продолжай по уже сохранённым связанным материалам и результатам чтений. Если несколько материалов нужны для одного вывода, объедини их чтение и сопоставление в одном задании. В итоге укажи, какие свежие данные не удалось проверить. Не вызывай инструменты этих источников и не подменяй их повторным поиском подключения. Если сохранённых данных недостаточно, объясни, что осталось неподтверждённым. Выбор retry разрешает новый вызов после восстановления доступа. Ошибка not_reachable сама по себе не означает отсутствие сведений в архиве и не подтверждает причину вроде отключённого VPN."

func toolResultNotReachable(result M) bool {
	if boolean(result, "outcome_unknown") || boolean(result, "needs_reconciliation") || result["ok"] == true {
		return false
	}
	problem := obj(result, "error")
	return !boolean(problem, "outcome_unknown") &&
		(result["status"] == toolNotReachable || result["error_code"] == toolNotReachable || problem["code"] == toolNotReachable ||
			boolean(result, "isError") && toolResultNotReachable(obj(result, "structuredContent")))
}

func (q *request) chatSourceFailure(runID, status string, result any) bool {
	if status == "COMPLETED" {
		return toolResultNotReachable(obj(M{"result": result}, "result"))
	}
	if status != "FAILED" {
		return false
	}
	return len(q.wfRows(`WITH RECURSIVE tree AS (
 SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree ON r.parent_id=tree.id)
 SELECT id FROM wf_steps WHERE run_id IN (SELECT id FROM tree) AND state='FAILED'
 AND operation->>'error_code'=$2 LIMIT 1`, runID, toolNotReachable)) > 0
}

func chatAvailabilitySourceKey(tool M) string {
	if source := str(tool, "source_id"); source != "" {
		return source
	}
	id := str(tool, "tool_id")
	if id == "" {
		id = str(tool, "id")
	}
	if owner, _, qualified := strings.Cut(id, ":"); qualified && owner != "mcp" {
		return owner
	}
	return id
}

func chatSourceSkipped(state, tool M) bool {
	return obj(obj(state, "source_availability"), chatAvailabilitySourceKey(tool))["choice"] == "without_fresh_data"
}

// Waiting here preserves the plan and every completed result. The review is a
// user decision about available evidence, not a replacement plan.
func (q *request) chatAwaitSourceChoice(env, step, run, state, current M, live *chatLiveWriter) (waiting, stopped bool) {
	original := obj(env, "original")
	if review := obj(state, "source_review"); len(review) > 0 {
		childID := str(review, "id")
		child := q.wfOne(`SELECT state,output FROM wf_runs WHERE id=$1`, childID)
		switch child["state"] {
		case "FAILED", "CANCELLED", "REJECTED":
			return false, true
		case "COMPLETED":
			value := q.chatReviewResult(childID, obj(obj(child, "output"), "context")["review_answer"])
			choice := stringsArray(obj(M{"value": value}, "value")["selected_ids"])
			if len(choice) != 1 || (choice[0] != "retry" && choice[0] != "without_fresh_data") {
				return false, true
			}
			decisions := obj(state, "source_availability")
			if decisions == nil {
				decisions = M{}
			}
			for _, outage := range workflowRecords(review["outages"]) {
				decisions[str(outage, "source_key")] = M{"source": outage["source"], "choice": choice[0]}
			}
			state["source_availability"] = decisions
			handled := stringSet{}
			for _, outage := range workflowRecords(review["outages"]) {
				handled[str(outage, "run_id")] = true
			}
			// Records are copies of the stored JSON: the marked slice is kept.
			observations := workflowRecords(state["observations"])
			for _, observation := range observations {
				if handled[str(observation, "run_id")] {
					observation["source_choice"] = choice[0]
				}
			}
			state["observations"] = observations
			delete(state, "source_review")
			delete(state, "step_batch")
			if choice[0] == "without_fresh_data" && len(obj(state, "execution_plan")) > 0 {
				state["replan_request"] = M{"reason": "Получен выбор пользователя о работе с недоступными источниками"}
			}
			if choice[0] == "without_fresh_data" && state["phase"] == "execute" {
				state["phase"] = "plan"
				state["failure"] = M{"kind": toolNotReachable, "message": "Пользователь выбрал продолжить по сохранённым материалам. Сохрани готовые результаты и составь оставшиеся шаги без свежих данных этого источника."}
			}
			state["retry_start_round"] = state["round"]
		default:
			live.publish(chatUpdate{Stage: "tool_wait", Message: q.chatWaitingMessage(original["id"])})
			return true, false
		}
	}
	var outages []M
	var labels []string
	seen := stringSet{}
	for _, observation := range workflowRecords(state["observations"]) {
		if observation["error_code"] != toolNotReachable || str(observation, "source_choice") != "" {
			continue
		}
		key := chatAvailabilitySourceKey(observation)
		label := str(observation, "source_label")
		if label == "" {
			label = str(observation, "name")
		}
		if label == "" {
			label = str(observation, "tool_id")
		}
		if !seen[key] {
			labels = append(labels, bounded(label, 150))
			seen[key] = true
		}
		outages = append(outages, M{"run_id": observation["run_id"], "source_key": key, "source": label})
	}
	if len(outages) == 0 {
		return false, false
	}
	args := M{
		"title": q.contactText("Источник сейчас недоступен", "Source currently unreachable", "暂时无法连接数据源"),
		"description": q.contactText("Не удалось получить свежие данные. Источники: ", "Could not fetch fresh data from: ", "无法获取最新数据，数据源：") +
			strings.Join(labels, ", ") + ". " + q.contactText("Продолжить по сохранённым материалам или дождаться подключения?", "Continue with saved materials or wait for the connection?", "使用已保存的资料继续，还是等待连接恢复？"),
		"answer_mode": "single",
		"options": []M{
			{"id": "without_fresh_data", "label": q.contactText("Продолжить по сохранённым материалам", "Continue with saved materials", "使用已保存的资料继续"), "value": "without_fresh_data"},
			{"id": "retry", "label": q.contactText("Подключение восстановлено, повторить чтение", "Connection restored, retry", "连接已恢复，重试"), "value": "retry"},
		},
	}
	frame, problem := q.chatStartTool(M{"tool_id": "core.review", "arguments": args},
		env, step, run, nil, str(step, "id")+":source-choice:"+hash(outages), current, true)
	if problem != "" {
		q.chatPause(state, original, str(args, "description"))
		return true, false
	}
	frame["outages"] = outages
	state["source_review"] = frame
	live.publish(chatUpdate{Stage: "tool_wait", Message: str(args, "description")})
	return true, false
}
