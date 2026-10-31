package server

import (
	"context"
	"strconv"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

// Queues, rather than the presence of an enabled installation, own the runtime.
// Keep live leases even after a pause/cancellation: their external outcome can
// still be reported. Expired non-idempotent effects must never start a retry.
func (s *Server) pluginHasWork(ctx context.Context, id, digest string) (bool, error) {
	return s.pluginWorkPending(ctx, s.Pool, id, digest, true)
}

func (s *Server) pluginWorkPending(ctx context.Context, db store.DB, id, digest string, includeLiveLeases bool) (bool, error) {
	paused, err := s.processingPausedOn(ctx, db)
	if err != nil {
		return false, err
	}
	var active bool
	err = db.QueryRow(ctx, `SELECT
 EXISTS(SELECT 1 FROM wf_steps w JOIN wf_runs r ON r.id=w.run_id
   WHERE w.operation->>'plugin_id'=$1 AND w.operation->>'digest'=$2
   AND (($3 AND w.state IN ('WAITING_PLUGIN','WAITING_EFFECT') AND w.lease_until>now()) OR
     (w.state='WAITING_PLUGIN' AND r.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED')
      AND (NOT $4::boolean OR r.object_type NOT IN ('rag_file','rag_source_file'))
      AND NOT EXISTS(SELECT 1 FROM chat_requests c WHERE r.object_type='chat' AND c.id::text=r.object_id AND c.control_state<>'RUNNING')
      AND (w.lease_until IS NULL OR (w.lease_until<now() AND
        (w.operation->>'side_effects' IS DISTINCT FROM 'true' OR w.operation->>'idempotent'='true'))))))
 OR EXISTS(SELECT 1 FROM plugin_resource_searches WHERE plugin_id=$1 AND (state='PENDING' OR (state='RUNNING' AND ($3 OR lease_until<now()))))
 OR EXISTS(SELECT 1 FROM external_resource_contexts WHERE plugin_id=$1 AND (state IN ('CHECK_PENDING','GET_PENDING') OR (state IN ('CHECKING','GETTING') AND ($3 OR lease_until<now()))))
 OR EXISTS(SELECT 1 FROM workflow_runs r JOIN plugin_installations p ON p.id=r.source_plugin_id
   JOIN communication_sources src ON src.id=p.source_id
   WHERE r.workflow_plugin_id=$1 AND r.workflow_digest=$2 AND p.enabled AND src.enabled
   AND (($3 AND r.state='RUNNING' AND r.lease_until>now()) OR
     (r.state IN ('PENDING','RUNNING') AND r.next_at<=now()
      AND (r.lease_until IS NULL OR r.lease_until<now())
      AND (NOT EXISTS(SELECT 1 FROM wf_runs g WHERE g.legacy_run_id=r.id AND g.graph->'nodes' @> '[{"type":"core.optional"}]'::jsonb)
        OR EXISTS(SELECT 1 FROM wf_runs g JOIN wf_steps step ON step.run_id=g.id WHERE g.legacy_run_id=r.id
         AND g.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') AND step.operation->>'kind'='optional_mr'
         AND step.state IN ('WAITING_TIME','PENDING','RUNNING'))))))
 OR EXISTS(SELECT 1 FROM communication_events e JOIN plugin_installations p ON p.source_id=e.source_id
   WHERE p.id=$1 AND e.event_type='external_task' AND e.analysis_result->>'manual_analysis_result'='pending')
 OR EXISTS(SELECT 1 FROM workflow_data_requests d JOIN workflow_runs r ON r.id=d.run_id
   WHERE r.source_plugin_id=$1 AND r.state='RUNNING' AND d.result IS NULL)`, id, digest, includeLiveLeases, paused).Scan(&active)
	return active, err
}

// signedPlugin locks the same installation before handing out a lease. The
// second queue check and STOPPING fence close the idle-check/claim race.
func (s *Server) stopIdlePlugin(ctx context.Context, id, digest string, process *pluginProcess) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var found string
	if err = tx.QueryRow(ctx, "SELECT id FROM plugin_installations WHERE id=$1 FOR UPDATE", id).Scan(&found); err != nil {
		return err
	}
	busy, err := s.pluginWorkPending(ctx, tx, id, digest, true)
	if err != nil || busy {
		return err
	}
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM component_statuses WHERE id=$1 AND status='BUSY' AND observed_at>=$2)", "plugin-"+id, process.startedAt).Scan(&busy); err != nil || busy {
		return err
	}
	if _, err = tx.Exec(ctx, "UPDATE plugin_installations SET runtime_state='STOPPING' WHERE id=$1", id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	process.stopping = true
	process.cancel()
	return nil
}

func pluginSyncDue(source M, settings map[string]string, now time.Time) bool {
	if pluginOnDemandSource(source) || str(obj(source, "package_manifest"), "kind") == "workflow" {
		return false
	}
	interval := 300
	// Compatibility with schedules embedded in already installed packages.
	// New packages expose poll_interval_seconds in their source settings.
	packageID := str(source, "package_id")
	if packageID == "" {
		packageID = str(obj(source, "package_manifest"), "id")
	}
	switch packageID {
	case "mts_link_meetings":
		interval = 900
	case "jira_resources":
		interval = 30
	case "tabs_new_services":
		interval = 900
	}
	if n := int(num(obj(source, "settings"), "poll_interval_seconds")); n > 0 {
		interval = n
	}
	if n, err := strconv.Atoi(settings["poll_interval_seconds"]); err == nil && n > 0 {
		interval = n
	}
	last := timestamp(source["last_sync_at"])
	// Failed attempts also observe the interval; they must not cause a crash loop.
	if observed := timestamp(source["sync_observed_at"]); observed != nil &&
		str(source, "sync_status") != "BUSY" && (last == nil || observed.After(*last)) {
		last = observed
	}
	if packageID == "tabs_new_services" {
		zone, err := time.LoadLocation("Europe/Moscow")
		if err != nil {
			return false
		}
		local := now.In(zone)
		if local.Weekday() == time.Saturday || local.Weekday() == time.Sunday || local.Hour() < 9 || local.Hour() >= 18 {
			return false
		}
		return last == nil || now.Unix()/900 > last.Unix()/900
	}
	return last == nil || !now.Before(last.Add(time.Duration(interval)*time.Second))
}

func pluginSyncFinished(source M, started time.Time) bool {
	observed := timestamp(source["sync_observed_at"])
	return observed != nil && !observed.Before(started) &&
		(str(source, "sync_status") == "OK" || str(source, "sync_status") == "DEGRADED" || str(source, "sync_status") == "ERROR")
}
