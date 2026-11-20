package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

type chatUpdate struct {
	Stage   string
	Message string
	Sources []M
	Answer  string
}

type chatLiveWriter struct {
	server *Server
	ctx    context.Context
	id     any
	update chatUpdate
	steps  []M
	last   time.Time
	loaded bool
}

func (w *chatLiveWriter) modelDraft(text string) {
	// Reset the published draft immediately when a provider's text boundary
	// invalidates content that was already visible.
	if text == "" || w.update.Stage == "answer" && !strings.HasPrefix(text, w.update.Answer) {
		w.publish(chatUpdate{Stage: "generating", Message: "Модель обрабатывает запрос"})
	}
	if text != "" {
		w.publish(chatUpdate{Stage: "answer", Message: "Модель формирует ответ", Answer: text})
	}
}

func (w *chatLiveWriter) publish(update chatUpdate) {
	if !w.loaded {
		w.loaded = true
		var sources, steps []byte
		err := w.server.Pool.QueryRow(w.ctx, `SELECT coalesce(stage,''),coalesce(message,''),sources,steps,coalesce(partial_answer,'') FROM chat_request_live WHERE request_id=$1`, w.id).Scan(&w.update.Stage, &w.update.Message, &sources, &steps, &w.update.Answer)
		if err == nil {
			_ = json.Unmarshal(sources, &w.update.Sources)
			_ = json.Unmarshal(steps, &w.steps)
		}
	}
	stageChanged := update.Stage != "" && update.Stage != w.update.Stage
	if update.Stage == "starting" && stageChanged {
		w.steps = nil
	}
	if update.Stage != "" {
		w.update.Stage, w.update.Message = update.Stage, update.Message
	}
	if stageChanged {
		w.steps = append(w.steps, M{"stage": update.Stage, "message": update.Message})
		if len(w.steps) > 16 {
			w.steps = w.steps[len(w.steps)-16:]
		}
	} else if update.Stage != "" {
		if len(w.steps) == 0 {
			w.steps = append(w.steps, M{"stage": update.Stage, "message": update.Message})
		} else {
			w.steps[len(w.steps)-1] = M{"stage": update.Stage, "message": update.Message}
		}
	}
	if update.Sources != nil {
		w.update.Sources = update.Sources
	} else if update.Stage == "starting" || update.Stage == "retrying" || update.Stage == "failed" {
		w.update.Sources = []M{}
	}
	if update.Answer != "" || update.Stage == "answer" || update.Stage == "generating" || update.Stage == "starting" || update.Stage == "retrying" || update.Stage == "failed" {
		w.update.Answer = update.Answer
	}
	if !stageChanged && time.Since(w.last) < 150*time.Millisecond {
		return
	}
	w.flush()
}

func (w *chatLiveWriter) flush() {
	if w == nil {
		return
	}
	sources := w.update.Sources
	if sources == nil {
		sources = []M{}
	}
	encoded, err := json.Marshal(sources)
	if err != nil {
		return
	}
	steps, err := json.Marshal(w.steps)
	if err != nil {
		return
	}
	_, err = w.server.Pool.Exec(w.ctx, `UPDATE chat_request_live SET revision=revision+1,
	 stage=$2,message=$3,sources=$4,partial_answer=$5,steps=$6,updated_at=now() WHERE request_id=$1`,
		w.id, w.update.Stage, w.update.Message, encoded, w.update.Answer, steps)
	if err != nil {
		slog.Warn("chat live update failed", "error", err)
	}
	w.last = time.Now()
}

func (s *Server) chatLiveRoute() {
	s.mux.HandleFunc("GET /api/v1/chat/requests/{id}/live", func(w http.ResponseWriter, r *http.Request) {
		id := strings.ToLower(r.PathValue("id"))
		if len(id) != 36 {
			writeJSON(w, 422, M{"detail": "Invalid UUID"})
			return
		}
		for i, ch := range id {
			if (i == 8 || i == 13 || i == 18 || i == 23) && ch != '-' ||
				(i != 8 && i != 13 && i != 18 && i != 23 && !strings.ContainsRune("0123456789abcdefABCDEF", ch)) {
				writeJSON(w, 422, M{"detail": "Invalid UUID"})
				return
			}
		}
		ctx := r.Context()
		var started bool
		var previous []byte
		wake, listener, unsubscribe := s.chatNotifications.subscribe(s, id)
		defer unsubscribe()
		select {
		case <-ctx.Done():
			return
		case <-listener.ready:
		}
		if listener.startupErr != nil {
			writeJSON(w, 503, M{"detail": "Chat update subscription unavailable"})
			return
		}
		heartbeat := time.NewTimer(15 * time.Second)
		defer heartbeat.Stop()
		for {
			row, err := store.One(ctx, s.Pool, `SELECT r.id,r.status,r.control_state,r.created_at,r.updated_at,r.completed_at,r.answer,r.references,r.error,r.debug,
             '[]'::jsonb AS debug_responses,
			 coalesce(l.revision,0) AS revision,coalesce(l.stage,'queued') AS stage,
			 coalesce(l.message,'') AS message,coalesce(l.sources,'[]'::jsonb) AS sources,
			 coalesce(l.steps,'[]'::jsonb) AS steps,
			 coalesce(l.partial_answer,'') AS partial_answer
			 FROM chat_requests r LEFT JOIN chat_request_live l ON l.request_id=r.id WHERE r.id=$1`, id)
			if err != nil {
				if !started {
					status := 500
					if errors.Is(err, pgx.ErrNoRows) {
						status = 404
					}
					writeJSON(w, status, M{"detail": "Chat request unavailable"})
				}
				return
			}
			status := str(row, "status")
			if !started {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				started = true
			}
			q := &request{Context: ctx, db: s.Pool, server: s}
			q.chatPublicFailureFields(row)
			data, e := json.Marshal(M{"messages": q.chatPublicDialogue(id), "suggestions": q.chatSuggestions(id), "type": "chat_update", "id": id, "status": status, "control_state": row["control_state"], "work_state": q.chatWorkState(row), "created_at": row["created_at"], "updated_at": row["updated_at"], "completed_at": row["completed_at"],
				"stage": row["stage"], "message": row["message"], "sources": row["sources"], "steps": row["steps"],
				"partial_answer": row["partial_answer"], "answer": row["answer"], "plan_progress": q.chatRequestPlanProgress(id, status),
				"references": row["references"], "error": row["error"], "debug": row["debug"], "debug_responses": row["debug_responses"]})
			if e != nil {
				return
			}
			if !bytes.Equal(previous, data) {
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
				if _, e = fmt.Fprintf(w, "data: %s\n\n", data); e != nil {
					return
				}
				if e = http.NewResponseController(w).Flush(); e != nil {
					return
				}
				previous = data
				heartbeat.Reset(15 * time.Second)
			}
			if status == "COMPLETED" || status == "FAILED" {
				return
			}
		wait:
			for {
				select {
				case <-ctx.Done():
					return
				case <-listener.done:
					return
				case <-wake:
					break wait
				case <-heartbeat.C:
					_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
					if _, e := fmt.Fprint(w, ": ping\n\n"); e != nil {
						return
					}
					if e := http.NewResponseController(w).Flush(); e != nil {
						return
					}
					heartbeat.Reset(15 * time.Second)
				}
			}
		}
	})
}
