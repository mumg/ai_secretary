package server

import "strconv"

func chatReviewProposalProblem(args M) string {
	if mode := str(args, "answer_mode"); mode != "" && mode != "confirmation" {
		return ""
	}
	var proposal []M
	switch args["proposal"].(type) {
	case []M, []any:
		proposal = workflowRecords(args["proposal"])
	}
	if len(proposal) > 0 {
		valid := true
		for _, field := range proposal {
			valid = valid && clean(str(field, "label")) != "" && clean(str(field, "value")) != ""
		}
		if valid {
			return ""
		}
	}
	return "core.review только задаёт вопрос пользователю и ничего не сохраняет и не выполняет. Для подтверждения нужен proposal: массив {label,value} с конкретными параметрами, которые пользователь увидит в чате; заголовок и общая фраза не являются предложением. Если подтверждение пользователя не требуется, не вызывай core.review: рабочие данные (макет, план, промежуточный результат) сохраняет core.chat_context.save с title, summary и value, а действие выполняет его инструмент. Для встречи покажи проверенные дату, начало, конец, часовой пояс и участников; если пользователь просил только подобрать время, верни найденные слоты итоговым ответом."
}

func (q *request) chatDirectReviewRun(run M) bool {
	if !validUUID(str(run, "parent_id")) {
		return false
	}
	parent := q.wfOne(`SELECT graph FROM wf_runs WHERE id=$1`, run["parent_id"])
	for _, node := range workflowDecode(parent["graph"]).Nodes {
		if node.Type == "builtin.chat.answer" {
			return true
		}
	}
	return false
}

func (q *request) chatEmptyConfirmationReview(item, run M) bool {
	if item["state"] != "PENDING" || item["kind"] == "gate" || run["object_type"] != "chat" || !q.chatDirectReviewRun(run) {
		return false
	}
	step := q.wfOne(`SELECT node_id FROM wf_steps WHERE id=$1`, item["step_id"])
	node, found := workflowDecode(run["graph"]).node(str(step, "node_id"))
	return found && node.Type == "core.review" && chatReviewProposalProblem(M{"answer_mode": obj(item, "choice")["mode"], "proposal": obj(obj(item, "envelope"), "context")["review_proposal"]}) != ""
}

func reviewProposalFields(payload M) []M {
	fields := []M{}
	for i, item := range workflowRecords(payload["review_proposal"]) {
		fields = append(fields, M{"path": []string{"review_proposal", strconv.Itoa(i), "value"}, "label": item["label"], "value": item["value"], "type": "multiline", "editable": false})
	}
	return fields
}

// Older chat workers could persist an empty confirmation. Return it to the
// planner without interpreting the absence of details as consent or rejection.
func (q *request) chatRetireEmptyConfirmation(run M) {
	items := q.wfRows(`SELECT w.id,w.step_id FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE r.id=$1 AND w.state='PENDING' AND w.kind!='gate' FOR UPDATE OF r,w SKIP LOCKED`, run["id"])
	for _, item := range items {
		q.wfExec(`UPDATE wf_reviews SET state='CANCELLED',updated_at=now() WHERE id=$1`, item["id"])
		q.wfExec(`UPDATE wf_steps SET state='FAILED',error=$2,updated_at=now() WHERE id=$1 AND state='WAITING_REVIEW'`, item["step_id"], chatReviewProposalProblem(M{}))
	}
	if len(items) > 0 {
		q.workflowRunState(run)
	}
}
