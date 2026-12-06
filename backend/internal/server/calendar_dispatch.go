package server

import (
	"context"
	"fmt"
)

// Claim commits before contacting Exchange. A crash or lost response after the
// claim requires reconciliation; it can never silently create a second meeting.
func (s *Server) dispatchWorkflowCalendar(ctx context.Context) bool {
	var step, run M
	var chatID string
	token := newID()
	worked, err := s.job(ctx, func(q *request) bool {
		for _, stale := range q.wfRows(`SELECT s.id,s.run_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE ` + workflowQueuePredicate(ctx, "r") + ` AND s.state='WAITING_TOOL' AND s.operation->>'kind'='calendar_create' AND s.operation->>'status'='SENDING' AND s.lease_until<now() FOR UPDATE OF r,s SKIP LOCKED`) {
			q.wfExec(`UPDATE wf_steps SET state='WAITING_EFFECT',error='Исход создания события неизвестен; проверьте календарь перед повтором',operation=jsonb_set(operation,'{status}','"UNKNOWN"') WHERE id=$1`, stale["id"])
			q.workflowRunState(q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, stale["run_id"]))
		}
		rows := q.wfRows(`SELECT s.* FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE ` + workflowQueuePredicate(ctx, "r") + ` AND s.state='WAITING_TOOL' AND s.operation->>'kind'='calendar_create' AND s.operation->>'status'='PENDING' AND r.mode='live' AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED') ORDER BY s.created_at FOR UPDATE OF r,s SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		step = rows[0]
		run = q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, step["run_id"])
		chatID = q.workflowChatRequestID(run)
		if !q.workflowActionFresh(run) {
			q.wfExec(`UPDATE wf_steps SET state='FAILED',error='Условия действия изменились' WHERE id=$1`, step["id"])
			q.workflowRunState(run)
			step = nil
			return true
		}
		op := obj(step, "operation")
		op["payload"] = q.calendarDeliveryArgs(obj(op, "payload"))
		q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(op))
		q.wfExec(`UPDATE wf_steps SET lease_token=$2,lease_until=now()+interval '5 minutes',operation=jsonb_set(operation,'{status}','"SENDING"') WHERE id=$1`, step["id"], token)
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "calendar_dispatching", M{"operation_id": step["id"]})
		return true
	})
	if err != nil || !worked || step == nil {
		return false
	}
	attempted := false
	result := M{}
	var usedArgs M
	executionCtx, stop := s.chatCancellationContext(ctx, chatID)
	defer stop()
	_, err = s.job(executionCtx, func(q *request) bool {
		// A claimed operation is already in flight; pause only blocks new claims.
		current := q.wfRows(`SELECT s.* FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE `+workflowQueuePredicate(ctx, "r")+` AND s.id=$1 AND s.lease_token=$2 AND s.state='WAITING_TOOL' AND r.state NOT IN ('CANCELLED','REJECTED')`, step["id"], token)
		if len(current) == 0 {
			return false
		}
		args := q.calendarDeliveryArgs(obj(obj(current[0], "operation"), "payload"))
		usedArgs = args
		if str(args, "exchange_timezone") == "" {
			result = M{"status": "unavailable", "reason": "unsupported_timezone", "timezone": args["timezone"], "invitations_sent": false}
			return true
		}
		source := q.calendarSource(str(args, "source_id"))
		start, end := calendarRange(args)
		emails := workflowMailAddresses(args["attendees"])
		owner := calendarOwner(source)
		if owner != "" {
			emails = append(emails, owner)
		}
		availability := exchangeAvailability(q.Context, q.calendarConfig(source), emails, start, end)
		availability["organizer_checked"] = owner != ""
		if owner == "" {
			availability["complete"] = false
		}
		if !boolean(availability, "complete") && !boolean(args, "allow_unknown") {
			result = M{"status": "unavailable", "availability": availability}
			return true
		}
		conflicts := false
		for _, p := range workflowRecords(availability["participants"]) {
			for _, interval := range workflowRecords(p["intervals"]) {
				if str(interval, "status") != "free" {
					conflicts = true
				}
			}
		}
		if conflicts && !boolean(args, "allow_conflicts") {
			result = M{"status": "conflict", "availability": availability}
			return true
		}
		// Validate the selected folder and its current write permission before sending.
		folder := `<t:DistinguishedFolderId Id="calendar"/>`
		if id := str(args, "calendar_id"); id != "" {
			folder = `<t:FolderId Id="` + esc(id) + `"/>`
		}
		info := q.ews(source, `<m:GetFolder><m:FolderShape><t:BaseShape>Default</t:BaseShape><t:AdditionalProperties><t:FieldURI FieldURI="folder:EffectiveRights"/></t:AdditionalProperties></m:FolderShape><m:FolderIds>`+folder+`</m:FolderIds></m:GetFolder>`)
		if info.First("CalendarFolder").Name == "" || info.First("EffectiveRights").First("CreateContents").Text != "true" {
			result = M{"status": "forbidden"}
			return true
		}
		args = q.calendarDeliveryArgs(args)
		usedArgs = args
		attempted = true
		response := q.ews(source, calendarCreateXML(args))
		item := response.First("ItemId")
		if item.Attr["Id"] == "" {
			panic(fmt.Errorf("Exchange did not return a calendar event ID"))
		}
		status := "created"
		if boolean(args, "draft_only") {
			status = "draft"
		}
		result = M{"status": status, "event_id": item.Attr["Id"], "change_key": item.Attr["ChangeKey"], "source_id": source["id"], "calendar_id": args["calendar_id"], "calendar_saved": true, "draft_only": boolean(args, "draft_only"), "invitations_sent": boolean(args, "send_invitations"), "start": args["start"], "end": args["end"], "timezone": args["timezone"]}
		return true
	})
	_, saveErr := s.job(context.WithoutCancel(ctx), func(q *request) bool {
		locked := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, run["id"])
		rows := q.wfRows(`SELECT * FROM wf_steps WHERE id=$1 AND lease_token=$2 FOR UPDATE`, step["id"], token)
		if len(rows) == 0 {
			return false
		}
		current := rows[0]
		if usedArgs != nil {
			op := obj(current, "operation")
			op["payload"] = usedArgs
			q.wfExec(`UPDATE wf_steps SET operation=$2 WHERE id=$1`, step["id"], workflowJSON(op))
		}
		cancelled := locked["state"] == "CANCELLED" || locked["state"] == "REJECTED"
		if err != nil {
			state := "FAILED"
			message := "Не удалось подготовить создание события"
			if attempted {
				state = "WAITING_EFFECT"
				message = "Исход создания события неизвестен; проверьте календарь перед повтором"
			}
			if cancelled {
				state = "CANCELLED"
			}
			q.wfExec(`UPDATE wf_steps SET state=$2,error=$3 WHERE id=$1`, step["id"], state, message)
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "calendar_error", M{"outcome_unknown": attempted, "message": message})
		} else if len(result) > 0 {
			output := workflowClone(obj(current, "input"))
			if usedArgs != nil {
				obj(output, "context")["proposed_calendar_event"] = usedArgs
			}
			obj(output, "context")["tool_result"] = result
			if cancelled {
				q.wfExec(`UPDATE wf_steps SET output=$2 WHERE id=$1`, step["id"], workflowJSON(output))
			} else {
				q.wfExec(`UPDATE wf_steps SET state='COMPLETED',output=$2,selected_outputs='[0]',error='' WHERE id=$1`, step["id"], workflowJSON(output))
				q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
				q.workflowAdvance(locked)
			}
			q.wfHistory(run["id"], step["id"], str(step, "node_id"), "calendar_result", M{"result": result, "after_cancel": cancelled})
		}
		if !cancelled {
			q.workflowRunState(locked)
		}
		return true
	})
	return saveErr == nil
}
