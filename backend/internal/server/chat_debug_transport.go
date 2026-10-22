package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"time"
)

// Viewers own unique notification channels and session advisory locks. Workers
// discover only open viewers; reopening always uses a fresh channel. There is
// no diagnostic table, replay log, or queue addressed to a future viewer.
func (h *llmDebugHub) send(event M, force bool) {
	h.Lock()
	if force || time.Since(h.checked) > 250*time.Millisecond {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		rows, err := h.server.Pool.Query(ctx, `SELECT classid::bigint,objid::bigint FROM pg_locks WHERE locktype='advisory' AND classid=hashtext('llm-debug:'||current_schema())::oid AND objsubid=2 AND granted AND database=(SELECT oid FROM pg_database WHERE datname=current_database())`)
		h.targets = nil
		if err == nil {
			for rows.Next() {
				var namespace, token int64
				if rows.Scan(&namespace, &token) == nil {
					h.targets = append(h.targets, fmt.Sprintf("improver_llm_debug_%08x_%08x", uint32(namespace), uint32(token)))
				}
			}
			rows.Close()
		}
		cancel()
		h.checked = time.Now()
	}
	targets := append([]string(nil), h.targets...)
	h.Unlock()
	if len(targets) == 0 {
		return
	}
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	messageID := newID()
	total := (len(data) + 4499) / 4500
	frames := make([]string, 0, total)
	for i, start := 0, 0; start < len(data); i, start = i+1, start+4500 {
		frames = append(frames, string(workflowJSON(M{"id": messageID, "part": i, "total": total, "data": base64.StdEncoding.EncodeToString(data[start:min(start+4500, len(data))])})))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	for _, target := range targets {
		_, _ = h.server.Pool.Exec(ctx, `SELECT pg_notify($1,frame) FROM unnest($2::text[]) AS frame`, target, frames)
	}
}
func (s *Server) chatDebugRoute() {
	s.mux.HandleFunc("GET /api/v1/chat/debug/live", func(w http.ResponseWriter, r *http.Request) {
		pooled, err := s.Pool.Acquire(r.Context())
		if err != nil {
			http.Error(w, "Debug stream unavailable", 503)
			return
		}
		conn := pooled.Hijack()
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = conn.Close(ctx)
		}()
		rawToken, _ := strconv.ParseUint(newID()[:8], 16, 32)
		token := int64(rawToken & 0x7fffffff)
		var namespace int64
		if conn.QueryRow(r.Context(), `SELECT hashtext('llm-debug:'||current_schema())::bigint`).Scan(&namespace) != nil {
			http.Error(w, "Debug stream unavailable", 503)
			return
		}
		channel := fmt.Sprintf("improver_llm_debug_%08x_%08x", uint32(namespace), uint32(token))
		if _, err = conn.Exec(r.Context(), "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
			http.Error(w, "Debug stream unavailable", 503)
			return
		}
		if _, err = conn.Exec(r.Context(), `SELECT pg_advisory_lock($1::integer,$2::integer)`, namespace, token); err != nil {
			http.Error(w, "Debug stream unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		write := func(data []byte) bool {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return false
			}
			return http.NewResponseController(w).Flush() == nil
		}
		if !write([]byte(`{"type":"connected"}`)) {
			return
		}
		type assembly struct {
			chunks [][]byte
			seen   int
		}
		pending := map[string]*assembly{}
		for {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			notification, err := conn.WaitForNotification(ctx)
			cancel()
			if err != nil {
				if r.Context().Err() != nil || conn.IsClosed() {
					return
				}
				if !write([]byte(`{"type":"ping"}`)) {
					return
				}
				continue
			}
			var frame struct {
				ID    string `json:"id"`
				Part  int    `json:"part"`
				Total int    `json:"total"`
				Data  string `json:"data"`
			}
			if json.Unmarshal([]byte(notification.Payload), &frame) != nil || frame.Total < 1 || frame.Total > 4096 || frame.Part < 0 || frame.Part >= frame.Total {
				return
			}
			part, err := base64.StdEncoding.DecodeString(frame.Data)
			if err != nil {
				return
			}
			item := pending[frame.ID]
			if item == nil {
				if len(pending) >= 8 {
					return
				}
				item = &assembly{chunks: make([][]byte, frame.Total)}
				pending[frame.ID] = item
			}
			if len(item.chunks) != frame.Total {
				return
			}
			if item.chunks[frame.Part] == nil {
				item.chunks[frame.Part] = part
				item.seen++
			}
			if item.seen == frame.Total {
				data := []byte{}
				for _, chunk := range item.chunks {
					data = append(data, chunk...)
				}
				delete(pending, frame.ID)
				if !write(data) {
					return
				}
			}
		}
	})
}
