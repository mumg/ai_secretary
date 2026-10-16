package server

import (
	"context"
	"log/slog"
	"time"
)

func (q *request) reconcileFilters(events []M, filters M) M {
	stats := M{"scanned": 0, "skipped": 0, "ignored": 0, "requeued": 0}
	stats["scanned"] = len(events)
	threads := map[string]M{}
	for _, event := range events {
		if event["event_type"] == "meeting_invitation" {
			continue
		}
		if filter := q.filteredWithSettings(event, filters); filter != nil {
			key := "skipped"
			if filter["state"] == "IGNORED" {
				key = "ignored"
			}
			if event["analysis_state"] != filter["state"] {
				stats[key] = stats[key].(int) + 1
			}
			if event["analysis_state"] == filter["state"] && hash(obj(obj(event, "analysis_result"), "filter")) == hash(pick(filter, "kind", "value")) {
				continue
			}
			threads[str(event, "source_id")+"\x00"+str(event, "thread_external_id")] = event
			q.update("communication_events", event["id"], M{"analysis_state": filter["state"], "analysis_error": nil, "analysis_model": nil, "analysis_result": M{"skipped": true, "filter": pick(filter, "kind", "value")}, "semantic_summary": event["subject"], "semantic_categories": []string{"Исключено из автоматического анализа"}, "semantic_version": currentSemanticVersion, "analyzed_at": time.Now(), "next_analysis_at": nil})
		} else if event["analysis_state"] == "SKIPPED" || event["analysis_state"] == "IGNORED" {
			threads[str(event, "source_id")+"\x00"+str(event, "thread_external_id")] = event
			q.update("communication_events", event["id"], M{"analysis_state": "PENDING", "analysis_error": nil, "analysis_model": nil, "analysis_result": M{}, "analysis_attempts": 0, "next_analysis_at": nil, "semantic_version": 0, "is_mailing": false, "mailing_version": 0})
			stats["requeued"] = stats["requeued"].(int) + 1
		}
	}
	for _, event := range threads {
		q.rebuildThread(event, M{})
	}
	return stats
}
func (q *request) requeueIdentity() int {
	count := 0
	for _, event := range q.rows("SELECT * FROM communication_events WHERE analysis_state='COMPLETED' AND analysis_model IS NOT NULL AND NOT is_mailing FOR UPDATE SKIP LOCKED") {
		if boolean(obj(obj(event, "analysis_result"), "assignment_signals"), "eligible") {
			continue
		}
		event["body"] = cleanEmail(str(event, "body"))
		if !boolean(q.assignment(event), "eligible") {
			continue
		}
		q.update("communication_events", event["id"], M{"analysis_state": "PENDING", "analysis_error": nil, "next_analysis_at": nil, "analysis_attempts": 0})
		count++
	}
	return count
}

// An append-only request per settings save avoids sharing worker locks with HTTP.
// The newest request supersedes older scans and always reads the current filters.
func (s *Server) processFilterReconciliation(ctx context.Context) bool {
	worked, err := s.job(ctx, func(q *request) bool {
		if !boolean(q.one("SELECT pg_try_advisory_xact_lock(hashtext('analysis-filter-reconciliation')) AS acquired"), "acquired") {
			return false
		}
		jobs := q.rows("SELECT * FROM analysis_filter_jobs ORDER BY id DESC LIMIT 1")
		if len(jobs) == 0 {
			return false
		}
		job := jobs[0]
		q.exec("DELETE FROM analysis_filter_jobs WHERE id<$1", job["id"])
		candidates := q.rows("SELECT id FROM communication_events WHERE ($1::uuid IS NULL OR id>$1::uuid) ORDER BY id LIMIT 100", job["cursor_id"])
		events := []M{}
		cursor := job["cursor_id"]
		for _, candidate := range candidates {
			rows := q.rows("SELECT * FROM communication_events WHERE id=$1 AND analysis_state<>'PROCESSING' FOR UPDATE SKIP LOCKED", candidate["id"])
			if len(rows) == 0 {
				break
			} // Retry this cursor after the active analysis releases it.
			events = append(events, rows[0])
			cursor = candidate["id"]
		}
		stats := obj(job, "stats")
		batch := q.reconcileFilters(events, obj(q.settings(), "analysis_filters"))
		for _, key := range []string{"scanned", "skipped", "ignored", "requeued"} {
			stats[key] = num(stats, key) + num(batch, key)
		}
		complete := len(candidates) < 100 && len(events) == len(candidates)
		if complete {
			q.exec("DELETE FROM analysis_filter_jobs WHERE id=$1", job["id"])
		} else {
			q.exec("UPDATE analysis_filter_jobs SET cursor_id=$2,stats=$3 WHERE id=$1", job["id"], cursor, stats)
		}
		message := "Применение фильтров к архиву"
		if complete {
			message = "Фильтры применены к архиву"
		}
		q.component("analysis-filters", M{"label": "Фильтры анализа", "component_type": "worker", "status": "OK", "message": message, "metrics": M{}, "ttl_seconds": nil})
		return complete || len(events) > 0
	})
	if err != nil {
		slog.Warn("archive filter reconciliation will be retried")
		return false
	}
	return worked
}
