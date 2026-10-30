package server

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Source adapters own transport and pagination. The scheduler owns the lease,
// transaction checkpoints, heartbeat, retry interval and source health policy.
// Folder scanning has a separate transaction contract: only a completed scan
// may delete missing files. It intentionally does not emulate a mail cursor.
type sourceSyncAdapter struct {
	Sync          func(*request, M, bool) int
	BlockAnalysis bool
}

var builtInSourceAdapters = map[string]sourceSyncAdapter{
	"imap":     {Sync: (*request).imapSync, BlockAnalysis: true},
	"exchange": {Sync: (*request).exchangeSync, BlockAnalysis: true},
	"mts_link": {Sync: (*request).mtsSync},
}

func (s *Server) syncSources(ctx context.Context) bool {
	_, e := s.job(ctx, func(q *request) bool {
		types := []string{}
		for kind := range builtInSourceAdapters {
			types = append(types, kind)
		}
		sources := q.rows("SELECT * FROM communication_sources WHERE enabled AND source_type=ANY($1::text[]) ORDER BY label", types)
		for _, source := range sources {
			interval := num(obj(source, "settings"), "poll_interval_seconds")
			if interval == 0 {
				interval = num(obj(q.settings(), "worker"), "poll_interval_seconds")
			}
			if last := timestamp(source["last_sync_at"]); last != nil && time.Since(*last) < time.Duration(interval)*time.Second {
				continue
			}
			id := str(source, "id")
			sourceType := str(source, "source_type")
			adapter := builtInSourceAdapters[sourceType]
			if num(source, "sync_failure_count") > 0 {
				rows := q.rows("SELECT observed_at FROM component_statuses WHERE id=$1", "source-"+id)
				if len(rows) > 0 {
					if last := timestamp(rows[0]["observed_at"]); last != nil && time.Since(*last) < time.Duration(interval)*time.Second {
						continue
					}
				}
			}
			started := time.Now()
			slog.Info("source sync started", "_log_component", sourceType, "source_id", id)
			items := 0
			_, syncErr := s.job(ctx, func(sourceQ *request) bool {
				sourceQ.exec("SELECT pg_advisory_xact_lock(hashtext($1))", "source:"+id)
				source = sourceQ.one("SELECT * FROM communication_sources WHERE id=$1 AND enabled", id)
				if adapter.BlockAnalysis {
					sourceQ.update("communication_sources", id, M{"sync_in_progress": true})
					sourceQ.checkpointSource(id)
				}
				stopHeartbeat := s.sourceHeartbeat(ctx, id, 30*time.Second)
				defer stopHeartbeat()
				items = adapter.Sync(sourceQ, source, false)
				stopHeartbeat()
				if adapter.BlockAnalysis {
					sourceQ.prepareSourceMailQueue(id)
				}
				sourceQ.update("communication_sources", id, M{"last_sync_at": time.Now(), "last_error": nil, "sync_failure_count": 0, "sync_in_progress": false})
				sourceQ.exec("SELECT pg_notify('improver_processing_wake','')")
				sourceQ.component("source-"+id, M{"label": source["label"], "component_type": "event_loader", "status": "OK", "message": nil, "metrics": M{}, "ttl_seconds": max(900, interval*3)})
				return true
			})
			if syncErr != nil {
				message := "Ошибка загрузки данных; проверьте соединение и учётные данные"
				var safe *sourceFailure
				if errors.As(syncErr, &safe) {
					message = safe.Error()
				}
				health := sourceSyncHealthAfter(source, "ERROR", message)
				failures, status, visibleMessage := health.Failures, health.Status, health.Message
				// Initial history stays blocked across failed checkpoints until a
				// complete retry. A later incremental failure keeps existing work available.
				update := M{"last_error": visibleMessage, "sync_failure_count": failures}
				if adapter.BlockAnalysis {
					update["sync_in_progress"] = source["last_sync_at"] == nil
				}
				q.update("communication_sources", id, update)
				q.component("source-"+id, M{"label": source["label"], "component_type": "event_loader", "status": status, "message": visibleMessage, "metrics": M{}, "ttl_seconds": max(900, interval*3)})
				slog.Warn("source sync failed", "_log_component", sourceType, "source_id", id, "reason", message, "error", syncErr, "consecutive_failures", failures, "duration_ms", time.Since(started).Milliseconds())
			} else {
				slog.Info("source sync completed", "_log_component", sourceType, "source_id", id, "items", items, "duration_ms", time.Since(started).Milliseconds())
			}
		}
		return false
	})
	if e != nil {
		slog.Warn("source sync failed")
	}
	return false
}
