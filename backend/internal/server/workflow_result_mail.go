package server

import "strings"

func workflowResultMailDefault() M {
	g := workflowLinear([]string{"core.trigger", "core.javascript", "core.send_mail", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "meeting_result", "action": M{
		"id": "send_summary", "label": "Отправить резюме", "primary": true, "on_check_failure": "disable",
		"checks": []M{
			{"path": "original.summary", "operator": "not_equals", "value": ""},
			{"path": "original.calendar_meeting_id", "operator": "exists"},
			{"path": "context.meeting_mail.available", "operator": "equals", "value": true},
			{"path": "context.meeting_mail.send_status", "operator": "not_in", "value": []string{"SENT", "DRAFT", "PENDING", "SENDING", "UNKNOWN"}},
			{"path": "context.meeting_mail.busy", "operator": "equals", "value": false},
		},
	}}
	g.Nodes[1].Name = "Подготовить письмо с резюме"
	g.Nodes[1].Parameters = M{"code": `const mail = context.meeting_mail;
context.outgoing = {source_id: mail.source_id, to: mail.to, subject: mail.subject,
 body: mail.body, inline_images: mail.inline_images};`}
	g.Nodes[2].Parameters = M{"source_id": "=context.outgoing.source_id", "to": "=context.outgoing.to", "subject": "=context.outgoing.subject", "body": "=context.outgoing.body", "inline_images": "=context.outgoing.inline_images", "append_signature": false}
	return M{"id": "builtin.result_mail", "name": "Отправить резюме встречи", "description": "Кнопка отправки резюме на результатах собрания; параметры письма готовит JavaScript, отправляет общий шаг", "graph": g}
}

// Calendar-derived data is available to ordinary JS/email steps. This does not
// queue or send anything and is safe during action applicability checks.
func (q *request) workflowResultMailContext(result M) M {
	visible := copyMap(result)
	q.resultMailState(visible)
	busy := len(q.wfRows(`SELECT id FROM wf_runs WHERE definition_id='builtin.result_mail' AND object_type IN ('result','meeting_result') AND object_id=$1 AND mode='live' AND state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') LIMIT 1`, result["id"])) > 0
	mail := M{"available": false, "busy": busy, "send_status": visible["send_status"]}
	if strings.TrimSpace(str(result, "summary")) == "" || result["calendar_meeting_id"] == nil {
		return mail
	}
	meeting := q.get("meetings", result["calendar_meeting_id"])
	if meeting["status"] == "CANCELLED" || timestamp(meeting["starts_at"]) == nil {
		return mail
	}
	sources := q.rows(`SELECT * FROM communication_sources WHERE enabled AND source_type='exchange' ORDER BY id`)
	var source M
	for _, candidate := range sources {
		if candidate["id"] == meeting["source_id"] || len(sources) == 1 {
			source = candidate
			break
		}
	}
	if source == nil {
		return mail
	}
	recipients := meetingRecipients(q.enrichLocalDirectoryMeeting(meeting), source)
	if len(recipients) == 0 {
		return mail
	}
	subject, body := q.meetingMailContent(result, meeting)
	images := []any{}
	for _, value := range meetingAttendees(obj(q.settings(), "mail_signature")["images"]) {
		if strings.Contains(body, "[[image:"+str(meetingPerson(value), "id")+"]]") {
			images = append(images, value)
		}
	}
	mail["available"], mail["source_id"], mail["to"] = true, source["id"], recipients
	mail["subject"], mail["body"], mail["inline_images"] = subject, body, images
	return mail
}

// Keep the result's existing delivery status while the actual transport remains
// the generic core.send_mail step. Locking the result prevents duplicate sends
// for one edit revision, including a race with the automatic delivery process.
func (q *request) workflowRegisterResultMail(run, step, payload M) {
	if run["mode"] != "live" || run["definition_id"] != "builtin.result_mail" || (run["object_type"] != "result" && run["object_type"] != "meeting_result") {
		return
	}
	result := q.one(`SELECT * FROM meeting_results WHERE id=$1 FOR UPDATE`, run["object_id"])
	rows := q.rows(`SELECT id FROM meeting_result_mailings WHERE result_id=$1 AND revision=$2`, result["id"], result["edit_revision"])
	if len(rows) > 0 {
		if rows[0]["id"] != step["id"] {
			fail(409, "Резюме этой версии уже поставлено в очередь; проверьте статус доставки")
		}
		return
	}
	q.exec(`INSERT INTO meeting_result_mailings(id,result_id,revision,source_id,recipients,subject,body,inline_images,draft_only) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, step["id"], result["id"], result["edit_revision"], payload["source_id"], workflowJSON(payload["recipients"]), payload["subject"], payload["body"], workflowJSON(payload["inline_images"]), boolean(payload, "draft_only"))
}

// Compatibility for Save-and-send and older clients: start the same published
// object action, respecting user-edited rules and the process enabled flag.
func (q *request) workflowStartResultSummaryAction(result M) M {
	q.workflowSeed()
	d := q.workflowDefinition("builtin.result_mail")
	if !boolean(d, "enabled") {
		fail(409, "Процесс отправки резюме отключён")
	}
	g := workflowDecode(d["graph"])
	var action M
	for _, candidate := range workflowGraphActions(g) {
		if candidate["id"] == "send_summary" {
			action = candidate
		}
	}
	input := q.workflowInput("result", str(result, "id"))
	if action == nil || !workflowActionSupports(action, "result", input) || !workflowActionApplicable(action, q.workflowActionContext(input)) {
		fail(409, "Отправка резюме недоступна: проверьте правила процесса, календарную встречу и статус доставки")
	}
	input["date"] = workflowDate()
	input["sender"] = M{"id": "owner", "kind": "application_user"}
	input["source"] = M{"id": "application", "kind": "action", "action_id": action["id"], "object_type": "result", "object_id": result["id"], "revision": result["updated_at"]}
	return q.workflowStart(d, g, str(action, "node"), input, "action:"+newID(), "live", "result", str(result, "id"), "", nil)
}
