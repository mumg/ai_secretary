package server

// Older calendar gates stored only context, while their actual arguments lived
// in the immutable run graph. Present those same arguments for pending reviews.
func (q *request) calendarReviewEnvelope(item, run M) (M, bool) {
	env := workflowClone(obj(item, "envelope"))
	if item["kind"] != "gate" {
		return env, false
	}
	steps := q.wfRows(`SELECT node_id FROM wf_steps WHERE id=$1`, item["step_id"])
	if len(steps) == 0 {
		return env, false
	}
	node, ok := workflowDecode(run["graph"]).node(str(steps[0], "node_id"))
	if !ok || node.Type != "core.calendar.event_create" {
		return env, false
	}
	if len(obj(obj(env, "context"), "proposed_calendar_event")) == 0 {
		args := workflowNodeParameters(node)
		for key, value := range args {
			args[key] = workflowParameter(value, env)
		}
		obj(env, "context")["proposed_calendar_event"] = args
	}
	if item["state"] == "PENDING" {
		obj(env, "context")["proposed_calendar_event"] = q.calendarDeliveryArgs(obj(obj(env, "context"), "proposed_calendar_event"))
	}
	return env, true
}

func (q *request) calendarReviewFields(event M) []M {
	event = obj(M{"event": q.toolTimeOutput(event)}, "event")
	fields := []M{}
	add := func(key, label, kind string, value any) {
		fields = append(fields, M{"path": []string{"proposed_calendar_event", key}, "label": label, "type": kind, "value": value, "editable": false})
	}
	add("subject", "Тема", "text", event["subject"])
	add("start", "Начало встречи", "datetime", event["start"])
	add("end", "Окончание встречи", "datetime", event["end"])
	add("timezone", "Часовой пояс", "text", q.now().Location().String())
	add("attendees", "Участники", "recipients", event["attendees"])
	add("location", "Место или ссылка", "text", event["location"])
	if str(event, "body") != "" {
		add("body", "Описание", "multiline", event["body"])
	}
	add("send_invitations", "Отправить приглашения", "boolean", boolean(event, "send_invitations"))
	if boolean(event, "draft_only") {
		add("draft_only", "Сохранить встречу без отправки", "boolean", true)
	}
	if boolean(event, "allow_conflicts") {
		add("allow_conflicts", "Разрешён конфликт занятости", "boolean", true)
	}
	if boolean(event, "allow_unknown") {
		add("allow_unknown", "Разрешена неизвестная занятость", "boolean", true)
	}
	return fields
}
