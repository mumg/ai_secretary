package server

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
)

func workflowMailAddresses(value any) []string {
	var raw []string
	switch value.(type) {
	case string:
		raw = []string{value.(string)}
	default:
		if value != nil {
			for _, v := range workflowMailAddressStrings(value) {
				raw = append(raw, v)
			}
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, s := range raw {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if strings.ContainsAny(s, "\r\n") {
			fail(422, "Адреса письма не должны содержать переносы строк")
		}
		addresses, err := mail.ParseAddressList(strings.ReplaceAll(s, ";", ","))
		if err != nil {
			fail(422, "Некорректный адрес получателя письма")
		}
		for _, a := range addresses {
			address := strings.ToLower(a.Address)
			if !strings.Contains(address, "@") {
				fail(422, "Некорректный адрес получателя письма")
			}
			if !seen[address] {
				seen[address] = true
				out = append(out, address)
			}
		}
	}
	if len(out) > 100 {
		fail(422, "Не более 100 получателей в одном поле письма")
	}
	return out
}
func workflowMailAddressStrings(value any) []string {
	var out []string
	switch values := value.(type) {
	case []string:
		out = values
	case []any:
		for _, v := range values {
			s, ok := v.(string)
			if !ok {
				fail(422, "Получатели должны быть строками адресов")
			}
			out = append(out, s)
		}
	default:
		fail(422, "Получатели должны быть строкой или массивом адресов")
	}
	return out
}
func (q *request) workflowMailSource(id string) M {
	var rows []M
	if id != "" {
		rows = q.rows(`SELECT * FROM communication_sources WHERE id=$1 AND enabled AND source_type='exchange'`, id)
	} else {
		rows = q.rows(`SELECT * FROM communication_sources WHERE enabled AND source_type='exchange' ORDER BY id`)
	}
	if len(rows) != 1 {
		fail(409, "Укажите включённый источник Exchange для отправки письма; автоматический выбор доступен для единственного источника")
	}
	return rows[0]
}
func workflowMailContent(value M) M {
	out := M{"source_id": value["source_id"], "signature": value["signature"], "draft_only": value["draft_only"], "inline_images": value["inline_images"]}
	for _, key := range []string{"to", "cc", "bcc"} {
		out[key] = workflowMailAddresses(value[key])
	}
	if len(out["to"].([]string))+len(out["cc"].([]string))+len(out["bcc"].([]string)) == 0 {
		fail(422, "Укажите получателей письма")
	}
	subject, ok := value["subject"].(string)
	if !ok || strings.TrimSpace(subject) == "" || len([]rune(subject)) > 998 || strings.ContainsAny(subject, "\r\n") {
		fail(422, "Укажите тему письма без переносов строк (до 998 символов)")
	}
	body, ok := value["body"].(string)
	if !ok || strings.TrimSpace(body) == "" || len(body) > 1024*1024 {
		fail(422, "Укажите содержимое письма в Markdown (до 1 МиБ)")
	}
	out["subject"], out["body"] = subject, body
	return out
}
func (q *request) workflowSendMail(n workflowNode, env, step, run M) (string, []int) {
	c := obj(env, "context")
	op := obj(step, "operation")
	var draft M
	if op["kind"] == "send_mail" {
		draft = obj(c, "mail")
		if len(draft) == 0 {
			draft = obj(op, "mail")
		}
		draft = workflowClone(draft)
		// The source and signature are trusted settings snapshots, not editable input.
		draft["source_id"], draft["signature"] = obj(op, "mail")["source_id"], obj(op, "mail")["signature"]
	} else {
		p := n.Parameters
		sourceID := ""
		if p["source_id"] != nil {
			v := workflowParameter(p["source_id"], env)
			sourceID, _ = v.(string)
		}
		source := q.workflowMailSource(sourceID)
		draft = M{"source_id": source["id"], "subject": env["title"], "body": c["body"], "to": c["to"], "cc": c["cc"], "bcc": c["bcc"]}
		for _, key := range []string{"subject", "body", "to", "cc", "bcc", "draft_only", "inline_images"} {
			if v, ok := p[key]; ok {
				draft[key] = workflowParameter(v, env)
			}
		}
		signature := workflowClone(obj(q.settings(), "mail_signature"))
		if v, ok := p["append_signature"]; ok && workflowParameter(v, env) == false {
			signature = M{}
		}
		draft["signature"] = str(signature, "text")
		op = M{"kind": "send_mail", "phase": "prepared", "status": "PREPARED", "signature": signature}
	}
	draft = workflowMailContent(draft)
	if q.outgoingMailDraftOnly() {
		draft["draft_only"] = true
	}
	c["mail"] = draft
	op["mail"] = draft
	q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(op))
	if !q.workflowActionFresh(run) {
		fail(409, "Объект действия изменился; запустите новый процесс с актуальным входом")
	}
	component := workflowComponent("core.send_mail", "Отправить письмо")
	if !q.workflowEffectApproved(n, env, step, run, component) {
		return "WAITING_REVIEW", []int{}
	}
	payload := workflowMailPayload(draft, obj(op, "signature"), str(step, "id"))
	if run["mode"] == "simulation" {
		c["simulated_action"] = M{"component": n.Type, "performed": false, "mail": draft, "body_with_signature": payload["body"], "body_html": meetingMailHTML(str(payload, "body"), meetingAttendees(payload["inline_images"]))}
		return "COMPLETED", []int{0}
	}
	op["phase"], op["status"], op["payload"] = "queued", "PENDING", payload
	q.workflowRegisterResultMail(run, step, payload)
	q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(op))
	q.wfHistory(run["id"], step["id"], n.ID, "mail_queued", M{"operation_id": step["id"], "mail": draft})
	return "WAITING_MAIL", []int{}
}
func workflowMailPayload(draft, signature M, id string) M {
	body := str(draft, "body")
	if text := strings.TrimSpace(str(signature, "text")); text != "" {
		body += "\n\n---\n\n" + text + "\n"
	}
	images := append([]any{}, meetingAttendees(draft["inline_images"])...)
	for _, v := range meetingAttendees(signature["images"]) {
		image := meetingPerson(v)
		if strings.Contains(body, "[[image:"+str(image, "id")+"]]") {
			images = append(images, image)
		}
	}
	return M{"id": id, "source_id": draft["source_id"], "recipients": draft["to"], "cc": draft["cc"], "bcc": draft["bcc"], "subject": draft["subject"], "body": body, "inline_images": images, "draft_only": boolean(draft, "draft_only")}
}
func workflowMailReceipt(step M, reconciled bool) M {
	status := "SENT"
	if boolean(obj(obj(step, "operation"), "mail"), "draft_only") {
		status = "DRAFT"
	}
	receipt := M{"operation_id": step["id"], "status": status, "source_id": obj(obj(step, "operation"), "mail")["source_id"], "reconciled": reconciled, "sent_at": nil, "saved_at": workflowDate()}
	if status == "SENT" {
		receipt["sent_at"] = receipt["saved_at"]
	}
	return receipt
}
func (q *request) workflowFinishMail(run, step M, reconciled bool) {
	output := workflowClone(obj(step, "output"))
	if mail := obj(obj(output, "context"), "mail"); len(mail) > 0 {
		mail["draft_only"] = boolean(obj(obj(step, "operation"), "mail"), "draft_only")
	}
	obj(output, "context")["mail_delivery"] = workflowMailReceipt(step, reconciled)
	if node, _ := workflowDecode(run["graph"]).node(str(step, "node_id")); node.Type == "core.people.request" {
		status := "sent"
		if workflowMailReceipt(step, reconciled)["status"] == "DRAFT" {
			status = "draft"
		}
		obj(output, "context")["tool_result"] = M{"request_id": step["id"], "status": status, "sent": status == "sent", "to": obj(obj(step, "operation"), "mail")["to"]}
	}
	op := obj(step, "operation")
	op["status"] = workflowMailReceipt(step, reconciled)["status"]
	q.workflowMeetingMailStatus(run, str(op, "status"), "")
	cancelled := run["state"] == "CANCELLED" || run["state"] == "REJECTED"
	state := "COMPLETED"
	if cancelled {
		state = "CANCELLED"
	}
	q.wfExec(`UPDATE wf_steps SET state=$2,output=$3,operation=$4,selected_outputs='[0]',error='',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1`, step["id"], state, workflowJSON(output), workflowJSON(op))
	kind := "mail_sent"
	if op["status"] == "DRAFT" {
		kind = "mail_draft_saved"
	}
	if cancelled {
		kind += "_after_cancel"
	}
	q.wfHistory(run["id"], step["id"], str(step, "node_id"), kind, M{"input": step["output"], "output": output, "changes": workflowDiff(obj(step, "output"), output)})
	if !cancelled {
		q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
		q.workflowAdvance(run)
	}
}
func (s *Server) dispatchWorkflowMail(ctx context.Context) bool {
	var step, run M
	var chatID string
	token := newID()
	worked, err := s.job(ctx, func(q *request) bool {
		expired := q.wfRows(`SELECT s.id,s.run_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE ` + workflowQueuePredicate(ctx, "r") + ` AND s.operation->>'kind'='send_mail' AND s.state='WAITING_MAIL' AND s.operation->>'status'='SENDING' AND s.lease_until<now() FOR UPDATE OF r,s SKIP LOCKED`)
		for _, e := range expired {
			q.wfExec(`UPDATE wf_steps SET state='WAITING_EFFECT',operation=jsonb_set(operation,'{status}','"UNKNOWN"'),error='Исход отправки письма неизвестен; проверьте папку Отправленные',updated_at=now() WHERE id=$1`, e["id"])
			q.workflowMeetingMailStatus(q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, e["run_id"]), "UNKNOWN", "Исход отправки неизвестен; требуется сверка")
			q.wfHistory(e["run_id"], e["id"], "", "mail_unknown", M{})
			q.workflowRunState(q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, e["run_id"]))
		}
		rows := q.wfRows(`SELECT s.* FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE ` + workflowQueuePredicate(ctx, "r") + ` AND s.state='WAITING_MAIL' AND s.operation->>'kind'='send_mail' AND s.operation->>'status'='PENDING' AND r.mode='live' AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED') ORDER BY s.created_at FOR UPDATE OF r,s SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		step = rows[0]
		run = q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, step["run_id"])
		chatID = q.workflowChatRequestID(run)
		if !q.workflowActionFresh(run) {
			q.wfExec(`UPDATE wf_steps SET state='FAILED',error='Объект действия изменился до отправки' WHERE id=$1`, step["id"])
			q.workflowRunState(run)
			return true
		}
		op := obj(step, "operation")
		if q.outgoingMailDraftOnly() {
			obj(op, "mail")["draft_only"], obj(op, "payload")["draft_only"] = true, true
			q.workflowMeetingMailDraft(run, step)
		}
		op["status"] = "SENDING"
		q.wfExec(`UPDATE wf_steps SET lease_token=$2,lease_until=now()+interval '10 minutes',operation=$3,updated_at=now() WHERE id=$1`, step["id"], token, workflowJSON(op))
		q.workflowMeetingMailStatus(run, "SENDING", "")
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "mail_dispatching", M{"operation_id": step["id"]})
		return true
	})
	if err != nil || !worked || step == nil {
		return false
	}
	// A stale action was stopped in the claim transaction.
	var active bool
	attempted := false
	executionCtx, stop := s.chatCancellationContext(ctx, chatID)
	defer stop()
	_, err = s.job(executionCtx, func(q *request) bool {
		current := q.wfRows(`SELECT s.*,r.state AS run_state FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE `+workflowQueuePredicate(ctx, "r")+` AND s.id=$1 AND s.lease_token=$2 AND s.operation->>'status'='SENDING'`, step["id"], token)
		if len(current) == 0 || current[0]["run_state"] == "CANCELLED" || current[0]["run_state"] == "REJECTED" {
			return false
		}
		active = true
		payload := obj(obj(current[0], "operation"), "payload")
		source := q.workflowMailSource(str(payload, "source_id"))
		images := meetingAttendees(payload["inline_images"])
		attempted = true
		draftOnly := boolean(payload, "draft_only")
		response := q.ews(source, ewsMeetingMail(payload, source, draftOnly || len(images) > 0))
		if draftOnly || len(images) > 0 {
			item := response.First("ItemId")
			id, key := item.Attr["Id"], item.Attr["ChangeKey"]
			if id == "" {
				panic(fmt.Errorf("Exchange did not return a draft item ID"))
			}
			for _, v := range images {
				attachment := q.ews(source, ewsMeetingInlineAttachment(id, key, meetingPerson(v)))
				if next := attachment.First("AttachmentId").Attr["RootItemChangeKey"]; next != "" {
					key = next
				}
			}
			if !draftOnly {
				q.ews(source, ewsSendMeetingDraft(id, key, source))
			}
		}
		return true
	})
	if !active {
		return true
	}
	_, saveErr := s.job(context.WithoutCancel(ctx), func(q *request) bool {
		lockedRun := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, run["id"])
		rows := q.wfRows(`SELECT * FROM wf_steps WHERE id=$1 AND lease_token=$2 FOR UPDATE`, step["id"], token)
		if len(rows) == 0 {
			return false
		}
		current := rows[0]
		if err == nil {
			q.workflowFinishMail(lockedRun, current, false)
			return true
		}
		state, status, message := "FAILED", "FAILED", "Не удалось подготовить источник для отправки письма"
		if attempted {
			state, status, message = "WAITING_EFFECT", "UNKNOWN", "Исход отправки письма неизвестен; проверьте папку Отправленные перед повтором"
		}
		if lockedRun["state"] == "CANCELLED" || lockedRun["state"] == "REJECTED" {
			state = "CANCELLED"
		}
		q.wfExec(`UPDATE wf_steps SET state=$2,operation=jsonb_set(operation,'{status}',to_jsonb($3::text)),error=$4,updated_at=now() WHERE id=$1`, current["id"], state, status, message)
		q.workflowMeetingMailStatus(lockedRun, status, message)
		q.wfHistory(run["id"], current["id"], str(current, "node_id"), "mail_failed", M{"message": message, "outcome_unknown": attempted})
		if lockedRun["state"] != "CANCELLED" && lockedRun["state"] != "REJECTED" {
			q.workflowRunState(lockedRun)
		}
		return true
	})
	return saveErr == nil
}

// Domain receipts do not alter the generic email transport or its parameters.
func (q *request) workflowMeetingMailStatus(run M, status, detail string) {
	if run["mode"] == "live" && run["object_type"] == "meeting_mail" {
		q.exec(`UPDATE meeting_result_mailings SET status=$2::text,error=nullif($3,''),claimed_at=CASE WHEN $2::text='SENDING' THEN now() ELSE claimed_at END,sent_at=CASE WHEN $2::text='SENT' THEN now() ELSE sent_at END WHERE id=$1`, run["object_id"], status, detail)
	}
	if run["mode"] == "live" && run["definition_id"] == "builtin.result_mail" {
		q.exec(`UPDATE meeting_result_mailings SET status=$2::text,error=nullif($3,''),claimed_at=CASE WHEN $2::text='SENDING' THEN now() ELSE claimed_at END,sent_at=CASE WHEN $2::text='SENT' THEN now() ELSE sent_at END WHERE id IN (SELECT id FROM wf_steps WHERE run_id=$1)`, run["id"], status, detail)
	}
}
