package server

import (
	"context"
	"errors"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/mcpclient"
)

func mcpSourceNotReachable(err error) bool {
	var failure *mcpclient.Failure
	return errors.As(err, &failure) && failure.NotReachable
}

func (q *request) mcpOperationComponent(op M) M {
	for _, component := range q.mcpToolComponents() {
		if component["id"] == op["component"] && component["digest"] == op["digest"] && component["mcp_source_id"] == op["source_id"] && component["mcp_tool_name"] == op["remote_name"] {
			return component
		}
	}
	fail(409, "Источник MCP отключён или контракт инструмента изменился")
	return nil
}

// SENDING is committed before any tool call. An interrupted non-idempotent call
// is reconciled by the existing WAITING_EFFECT flow, never replayed on restart.
func (s *Server) dispatchMCPTools(ctx context.Context) bool {
	var step, run M
	token := newID()
	worked, err := s.job(ctx, func(q *request) bool {
		rows := q.wfRows(`SELECT s.* FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE ` + workflowQueuePredicate(ctx, "r") + ` AND s.state='WAITING_PLUGIN' AND s.operation->>'kind'='mcp' AND s.operation->>'status'='PENDING' AND r.mode='live' AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED') AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING') ORDER BY s.created_at FOR UPDATE OF r,s SKIP LOCKED LIMIT 1`)
		if len(rows) == 0 {
			return false
		}
		step = rows[0]
		run = q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, step["run_id"])
		if !q.workflowActionFresh(run) {
			q.wfExec(`UPDATE wf_steps SET state='FAILED',error='Объект действия изменился до вызова MCP' WHERE id=$1`, step["id"])
			q.workflowRunState(run)
			step = nil
			return true
		}
		op := obj(step, "operation")
		op["status"] = "SENDING"
		q.wfExec(`UPDATE wf_steps SET operation=$3,lease_token=$2,lease_until=now()+interval '10 minutes',updated_at=now() WHERE id=$1`, step["id"], token, workflowJSON(op))
		q.wfHistory(run["id"], step["id"], str(step, "node_id"), "mcp_dispatching", M{"operation_id": step["id"], "source_id": op["source_id"]})
		return true
	})
	if err != nil || !worked || step == nil {
		return worked && err == nil
	}
	active, attempted, notReachable := false, false, false
	var result map[string]any
	executionCtx := ctx
	if run["object_type"] == "chat" {
		var stop context.CancelFunc
		executionCtx, stop = s.chatCancellationContext(ctx, str(run, "object_id"))
		defer stop()
	}
	leaseCtx, stopLease := context.WithCancel(executionCtx)
	leaseDone := make(chan struct{})
	go func() {
		defer close(leaseDone)
		tick := time.NewTicker(time.Minute)
		defer tick.Stop()
		for {
			select {
			case <-leaseCtx.Done():
				return
			case <-tick.C:
				_, _ = s.job(leaseCtx, func(q *request) bool {
					q.wfExec(`UPDATE wf_steps SET lease_until=now()+interval '10 minutes'
WHERE id=$1 AND lease_token=$2 AND state='WAITING_PLUGIN'`, step["id"], token)
					return true
				})
			}
		}
	}()
	_, err = s.job(executionCtx, func(q *request) bool {
		rows := q.wfRows(`SELECT s.*,r.state AS run_state FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE `+workflowQueuePredicate(ctx, "r")+` AND s.id=$1 AND s.lease_token=$2 AND s.state='WAITING_PLUGIN' AND s.operation->>'status'='SENDING' AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED') AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING')`, step["id"], token)
		if len(rows) == 0 {
			return false
		}
		active = true
		op := obj(rows[0], "operation")
		source := q.one(`SELECT * FROM communication_sources WHERE id=$1 AND enabled AND NOT configuration_deleted AND source_type='mcp' FOR SHARE`, op["source_id"])
		component := q.mcpOperationComponent(op)
		if !q.workflowActionFresh(run) || !workflowValidateSchema(obj(component, "parameters_schema"), obj(op, "parameters")) {
			fail(409, "Изменились объект или аргументы действия MCP")
		}
		callCtx := q.Context
		if timeout := mcpConfig(obj(source, "settings")).Timeout; timeout > 0 {
			var cancel context.CancelFunc
			callCtx, cancel = context.WithTimeout(callCtx, timeout)
			defer cancel()
		}
		session, connectErr := q.mcpSession(callCtx, source)
		if connectErr != nil {
			notReachable = mcpSourceNotReachable(connectErr)
			panic(&sourceFailure{message: connectErr.Error()})
		}
		defer session.Close()
		tools, listErr := session.Tools(callCtx)
		if listErr != nil {
			notReachable = mcpSourceNotReachable(listErr)
			panic(&sourceFailure{message: listErr.Error()})
		}
		matched := false
		cache := q.mcpCached(source)
		for _, tool := range tools {
			if tool.Name != str(op, "remote_name") {
				continue
			}
			// Normalize absent outputSchema just as in the persisted catalog.
			if tool.OutputSchema == nil {
				tool.OutputSchema = map[string]any{}
			}
			matched = mcpComponent(source, cache, tool)["digest"] == op["digest"]
		}
		if !matched {
			fail(409, "Контракт MCP изменился; обновите каталог источника и перезапустите действие")
		}
		// Discovery can take time; recheck cancellation and user updates before
		// sending the first non-idempotent request.
		if len(q.wfRows(`SELECT r.id FROM wf_runs r JOIN wf_steps s ON s.run_id=r.id WHERE s.id=$1 AND s.state='WAITING_PLUGIN' AND s.lease_token=$2 AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED','FAILED') AND NOT EXISTS(SELECT 1 FROM chat_requests cq WHERE r.object_type='chat' AND cq.id::text=r.object_id AND cq.control_state<>'RUNNING')`, step["id"], token)) == 0 || !q.workflowActionFresh(run) {
			fail(409, "Действие MCP отменено или его условия изменились")
		}
		attempted = true
		var callErr error
		result, callErr = session.Call(callCtx, str(op, "remote_name"), obj(op, "parameters"))
		if callErr != nil {
			panic(&sourceFailure{message: callErr.Error()})
		}
		return true
	})
	stopLease()
	<-leaseDone
	if !active {
		return true
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	_, saveErr := s.job(saveCtx, func(q *request) bool {
		lockedRun := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 FOR UPDATE`, run["id"])
		rows := q.wfRows(`SELECT * FROM wf_steps WHERE id=$1 AND lease_token=$2 FOR UPDATE`, step["id"], token)
		if len(rows) == 0 {
			return false
		}
		current := rows[0]
		op := obj(current, "operation")
		cancelled := lockedRun["state"] == "CANCELLED" || lockedRun["state"] == "REJECTED"
		if err != nil {
			state, status, message := "FAILED", "FAILED", "Не удалось подготовить вызов MCP; проверьте источник и актуальность каталога"
			if safe, ok := err.(*sourceFailure); ok {
				message = safe.Error()
			}
			if attempted {
				state, status, message = "WAITING_EFFECT", "UNKNOWN", "Исход вызова MCP неизвестен; проверьте результат на внешнем сервере перед повтором"
			}
			if cancelled {
				state = "CANCELLED"
			}
			if notReachable && !attempted && !cancelled {
				op["error_code"] = toolNotReachable
			}
			op["status"] = status
			q.wfExec(`UPDATE wf_steps SET state=$2,operation=$3,error=$4,lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1`, current["id"], state, workflowJSON(op), message)
			q.wfHistory(run["id"], current["id"], str(current, "node_id"), "mcp_failed", M{"message": message, "outcome_unknown": attempted, "error_code": op["error_code"]})
		} else {
			output := workflowClone(obj(current, "output"))
			obj(output, "context")["tool_result"] = result
			validateWorkflowEnvelope(output)
			op["status"] = "COMPLETED"
			state, kind := "COMPLETED", "mcp_completed"
			if cancelled {
				state, kind = "CANCELLED", "effect_after_cancel"
			}
			q.wfExec(`UPDATE wf_steps SET state=$2,output=$3,operation=$4,selected_outputs='[0]',error='',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1`, current["id"], state, workflowJSON(output), workflowJSON(op))
			q.wfHistory(run["id"], current["id"], str(current, "node_id"), kind, M{"input": current["output"], "output": output, "changes": workflowDiff(obj(current, "output"), output)})
			if !cancelled {
				q.wfExec(`UPDATE wf_runs SET output=$2 WHERE id=$1`, run["id"], workflowJSON(output))
				q.workflowAdvance(lockedRun)
			}
		}
		if !cancelled {
			q.workflowRunState(q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, run["id"]))
		}
		return true
	})
	return saveErr == nil
}
