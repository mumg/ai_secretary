package server

import (
	"encoding/json"
	"sync"
	"time"
)

// The debugger is a live fan-out, not a log. It keeps no completed calls or
// replay buffer; closing the last viewer drops all diagnostic traffic.
type llmDebugHub struct {
	sync.Mutex
	clients map[chan []byte]struct{}
	server  *Server
	targets []string
	checked time.Time
}

func (h *llmDebugHub) subscribe() (chan []byte, func()) {
	h.Lock()
	if h.clients == nil {
		h.clients = map[chan []byte]struct{}{}
	}
	ch := make(chan []byte, 64)
	h.clients[ch] = struct{}{}
	h.Unlock()
	return ch, func() {
		h.Lock()
		defer h.Unlock()
		if _, ok := h.clients[ch]; ok {
			delete(h.clients, ch)
			close(ch)
		}
	}
}
func (h *llmDebugHub) publish(event M) {
	h.Lock()
	defer h.Unlock()
	if len(h.clients) == 0 {
		return
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	for ch := range h.clients {
		select {
		case ch <- data:
		default:
			delete(h.clients, ch)
			close(ch)
		}
	}
}

type chatDebugAttempt struct {
	hub *llmDebugHub
	row M
}

func (h *llmDebugHub) begin(call AnalysisRequest, cfg M) *chatDebugAttempt {
	a := &chatDebugAttempt{hub: h, row: M{"id": newID(), "purpose": string(call.Purpose), "schema": call.Schema, "model": str(cfg, "model"), "connection_id": str(cfg, "connection_id"), "started_at": time.Now().UTC().Format(time.RFC3339Nano)}}
	a.emit("started", M{"status": "RUNNING"})
	return a
}
func (a *chatDebugAttempt) emit(kind string, fields M) {
	row := M{}
	for k, v := range a.row {
		row[k] = v
	}
	for k, v := range fields {
		row[k] = v
	}
	event := M{"type": "llm_debug", "event": kind, "call": row}
	if a.hub.server != nil {
		a.hub.send(event, kind == "started" || kind == "request" || kind == "tool_result" || kind == "decision_rejected")
		return
	}
	a.hub.publish(event)
}
func (a *chatDebugAttempt) request(payload M) { a.emit("request", M{"request": payload}) }

// Tool results and rejected decisions are diagnostic execution data, not
// another model call. They travel only in the live stream.
func (h *llmDebugHub) executionEvent(kind, id string, original M, fields M) {
	a := &chatDebugAttempt{hub: h, row: M{
		"id": id, "request_id": original["id"], "purpose": "chat_step_execution",
		"completed_at": time.Now().UTC().Format(time.RFC3339Nano),
	}}
	a.emit(kind, fields)
}

func (h *llmDebugHub) toolResult(original, observation M) {
	h.executionEvent("tool_result", "tool:"+str(original, "id")+":"+str(observation, "run_id"), original, pick(observation, "status", "tool_id", "run_id", "result", "errors", "error", "artifact", "execution_step_id"))
}

func (h *llmDebugHub) decisionRejected(original, decision M, problem string) {
	h.executionEvent("decision_rejected", "rejected:"+str(original, "id")+":"+newID(), original, M{"status": "REJECTED", "action": decision["action"], "execution_step_id": decision["execution_step_id"], "decision": decision, "error": M{"message": problem}})
}

func (a *chatDebugAttempt) append(text string) {
	if text != "" {
		a.emit("delta", M{"text": text})
	}
}
func (a *chatDebugAttempt) reasoning(text string) {
	if text != "" {
		a.emit("reasoning", M{"text": text})
	}
}
func (a *chatDebugAttempt) finish(err error) {
	fields := M{"status": "COMPLETED", "completed_at": time.Now().UTC().Format(time.RFC3339Nano)}
	if err != nil {
		fields["status"] = "FAILED"
		fields["error"] = err.Error()
	}
	a.emit("finished", fields)
}
func (q *request) chatRequestRead(row M) M {
	// Compatibility for clients from the former persistent per-message debugger.
	row["debug"] = false
	row["debug_responses"] = []M{}
	row["messages"] = q.chatPublicDialogue(row["id"])
	row["suggestions"] = q.chatSuggestions(row["id"])
	if live := q.rows(`SELECT stage,message,sources,steps,partial_answer FROM chat_request_live WHERE request_id=$1`, row["id"]); len(live) > 0 {
		q.chatPublicFailureFields(live[0])
		row["live"] = live[0]
	}
	q.chatPublicFailureFields(row)
	row["work_state"] = q.chatWorkState(row)
	row["plan_progress"] = q.chatRequestPlanProgress(row["id"], str(row, "status"))
	return project("ChatRequestRead", row)
}
