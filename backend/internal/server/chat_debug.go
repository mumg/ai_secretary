package server

import (
	"encoding/json"
	"strings"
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
		a.hub.send(event, kind == "started" || kind == "request" || strings.HasPrefix(kind, "program_"))
		return
	}
	a.hub.publish(event)
}
func (a *chatDebugAttempt) request(payload M) { a.emit("request", M{"request": payload}) }

// A returned value is diagnostic execution data, not another model call or a
// claim that all delivery checks passed. Keep the complete JSON (including null
// and arrays) in the live stream only; model context projection stays separate.
func (h *llmDebugHub) programResult(original, program M, value any) {
	h.programEvent("program_result", original, program, "", M{"status": "RETURNED", "program": obj(program, "plan")["program"], "result": value})
}

func (h *llmDebugHub) programEvent(kind string, original, program M, suffix string, fields M) {
	a := &chatDebugAttempt{hub: h, row: M{
		"id":         "program:" + str(original, "id") + ":" + str(program, "revision") + suffix,
		"request_id": original["id"], "revision": program["revision"],
		"execution_step_id": obj(program, "plan")["execution_step_id"],
		"purpose":           "chat_program_execution",
		"completed_at":      time.Now().UTC().Format(time.RFC3339Nano),
	}}
	a.emit(kind, fields)
}

func (h *llmDebugHub) programError(original, program M) {
	h.programEvent("program_error", original, program, ":error", M{
		"status": "FAILED", "phase": "execution", "program": obj(program, "plan")["program"],
		"error": chatProgramCorrectionError(program), "source_artifact": program["source_artifact"],
	})
}

func (h *llmDebugHub) programRejected(original, decision, source M, problem string) {
	h.programEvent("program_error", original, M{"revision": source["id"], "plan": decision}, ":rejected", M{
		"status": "REJECTED", "phase": "validation", "program": decision["program"],
		"assertions": decision["assertions"], "error": M{"message": problem}, "source_artifact": source,
	})
}

func (h *llmDebugHub) programToolResult(original, program, entry M) {
	h.programEvent("program_tool_result", original, program, ":tool:"+str(entry, "run_id"), pick(entry, "status", "tool_id", "run_id", "result", "error", "artifact"))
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
		row["live"] = live[0]
	}
	row["work_state"] = q.chatWorkState(row)
	return project("ChatRequestRead", row)
}
