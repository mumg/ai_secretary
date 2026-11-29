package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"
)

type liveState struct {
	mu                sync.Mutex
	ready             bool
	subscribers       map[chan string]bool
	statusMu          sync.Mutex
	statusSnapshot    M
	statusAt          time.Time
	statusRefreshing  bool
	statusRefreshDone chan struct{}
	statusRefreshErr  error
}

func (s *Server) Start(ctx context.Context) {
	go s.maintainLLMRecent(ctx)
	s.startGateway(ctx)
	go s.listenChanges(ctx)
}
func (s *Server) publish(topic string) {
	switch topic {
	case "workflows", "workflow", "review", "all", "delegations", "tasks", "meetings", "contexts", "results", "threads", "events", "chat", "status":
	default:
		return
	}
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	for ch := range s.live.subscribers {
		select {
		case ch <- topic:
		default:
		drain:
			for {
				select {
				case <-ch:
				default:
					break drain
				}
			}
			ch <- "all"
		}
	}
}
func (s *Server) listenChanges(ctx context.Context) {
	for ctx.Err() == nil {
		conn, e := pgx.Connect(ctx, s.Config.DatabaseURL)
		if e == nil {
			_, e = conn.Exec(ctx, "LISTEN improver_changes")
		}
		if e == nil {
			s.live.mu.Lock()
			s.live.ready = true
			s.live.mu.Unlock()
			s.publish("all")
			ticks := 0
			for ctx.Err() == nil {
				wait, cancel := context.WithTimeout(ctx, 20*time.Second)
				notification, err := conn.WaitForNotification(wait)
				cancel()
				if err != nil {
					if ctx.Err() != nil {
						break
					}
					if wait.Err() == context.DeadlineExceeded {
						if e = conn.Ping(ctx); e != nil {
							break
						}
						ticks++
						if ticks%15 == 0 {
							s.publish("all")
						} else {
							s.publish("status")
						}
						continue
					}
					break
				}
				s.publish(notification.Payload)
			}
		}
		s.live.mu.Lock()
		s.live.ready = false
		s.live.mu.Unlock()
		if conn != nil {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			conn.Close(closeCtx)
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (s *Server) realtime(w http.ResponseWriter, r *http.Request) {
	if !AllowedOrigin(r.Header.Get("Origin"), r.Host, true) {
		http.Error(w, "Forbidden", 403)
		return
	}
	s.live.mu.Lock()
	ready := s.live.ready
	s.live.mu.Unlock()
	if !ready {
		http.Error(w, "Realtime unavailable", 503)
		return
	}
	conn, e := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if e != nil {
		return
	}
	defer conn.CloseNow()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	ch := make(chan string, 16)
	s.live.mu.Lock()
	s.live.subscribers[ch] = true
	s.live.mu.Unlock()
	defer func() { s.live.mu.Lock(); delete(s.live.subscribers, ch); s.live.mu.Unlock() }()
	ch <- "all"
	go func() {
		defer cancel()
		for {
			readCtx, stop := context.WithTimeout(ctx, 65*time.Second)
			kind, data, e := conn.Read(readCtx)
			stop()
			if e != nil {
				return
			}
			if kind != websocket.MessageText || string(data) != "pong" {
				conn.Close(websocket.StatusPolicyViolation, "Expected pong")
				return
			}
		}
	}()
	send := func(value M) error {
		data, e := json.Marshal(value)
		if e != nil {
			return e
		}
		writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		return conn.Write(writeCtx, websocket.MessageText, data)
	}
	var lastStatus time.Time
	snapshotUnavailable := false
	sendStatus := func() error {
		if r.URL.Query().Get("status") != "1" || time.Since(lastStatus) < time.Second {
			return nil
		}
		snapshotCtx, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		snapshot, err := s.statusSnapshot(snapshotCtx)
		if err != nil {
			// A busy pool or a slow database must not look like a dead server
			// to connected clients: skip the frame and retry on the next tick.
			if !snapshotUnavailable {
				snapshotUnavailable = true
				slog.Warn("status snapshot unavailable; realtime socket stays open", "error", err)
			}
			return nil
		}
		snapshotUnavailable = false
		lastStatus = time.Now()
		return send(M{"type": "status", "data": snapshot})
	}
	if sendStatus() != nil {
		return
	}
	statusTicker := time.NewTicker(time.Second)
	defer statusTicker.Stop()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case topic := <-ch:
			pending := map[string]bool{topic: true}
			timer := time.NewTimer(200 * time.Millisecond)
		batch:
			for {
				select {
				case topic = <-ch:
					pending[topic] = true
				case <-timer.C:
					break batch
				case <-ctx.Done():
					timer.Stop()
					return
				}
			}
			topics := []string{}
			for topic := range pending {
				topics = append(topics, topic)
			}
			sort.Strings(topics)
			if sendStatus() != nil {
				return
			}
			if send(M{"type": "changed", "topics": topics}) != nil {
				return
			}
			if send(M{"type": "ping"}) != nil {
				return
			}
		case <-statusTicker.C:
			if sendStatus() != nil {
				return
			}
		case <-ticker.C:
			s.live.mu.Lock()
			ready = s.live.ready
			s.live.mu.Unlock()
			if !ready {
				conn.Close(websocket.StatusTryAgainLater, "Listener reconnecting")
				return
			}
			if send(M{"type": "ping"}) != nil {
				return
			}
		}
	}
}

func copyMap(m M) M {
	r := M{}
	for k, v := range m {
		r[k] = v
	}
	return r
}
func (q *request) statusRead(row M) M {
	if expires := timestamp(row["expires_at"]); expires != nil && !expires.After(time.Now()) {
		row["status"] = "STALE"
		if row["message"] == nil {
			row["message"] = "Heartbeat не обновлён вовремя"
		}
	}
	return project("ComponentStatusRead", row)
}
func (q *request) component(id string, m M) M {
	rows := q.rows("SELECT * FROM component_statuses WHERE id=$1 FOR UPDATE", id)
	observed := timestamp(m["observed_at"])
	if observed == nil {
		now := time.Now().UTC()
		observed = &now
	}
	if len(rows) > 0 {
		if t := timestamp(rows[0]["observed_at"]); t != nil && t.After(*observed) {
			return project("ComponentStatusRead", rows[0])
		}
	}
	v := pick(m, "label", "component_type", "status", "message", "metrics")
	v["observed_at"] = *observed
	v["expires_at"] = nil
	if ttl, ok := m["ttl_seconds"]; !ok || ttl != nil {
		seconds := num(m, "ttl_seconds")
		if !ok {
			seconds = 300
		}
		v["expires_at"] = observed.Add(time.Duration(seconds) * time.Second)
	}
	var row M
	if len(rows) == 0 {
		v["id"] = id
		row = q.insert("component_statuses", v)
	} else {
		row = q.update("component_statuses", id, v)
	}
	return project("ComponentStatusRead", row)
}
func (s *Server) systemRoutes() {
	s.mux.HandleFunc("GET /api/v1/realtime", s.realtime)
	s.route("GET /api/v1/system/capabilities", false, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		return M{
			"api_level":            2,
			"min_client_api_level": 1,
			"features": M{
				"mobile_replica":       true,
				"mobile_replica_delta": true,
				"viewed_state":         true,
			},
		}
	})
	s.route("GET /api/v1/system/version", false, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"current_version": s.Version}
	})
	s.route("POST /api/v1/system/version/check", false, func(q *request) any {
		q.w.Header().Set("Cache-Control", "no-store")
		return M{"current_version": s.Version}
	})
	s.route("PUT /api/v1/system/components/{component}", true, func(q *request) any {
		id := q.r.PathValue("component")
		if !sourceID.MatchString(id) {
			fail(422, "Invalid component ID")
		}
		if strings.HasPrefix(id, "llm-") || strings.HasPrefix(id, "source-") || id == "worker-main" || id == "ollama" || id == "processing" || id == "ollama-semaphore" {
			fail(409, "Component ID is reserved")
		}
		m := q.body()
		textField(m, "label", 1, 255, true)
		enum(m, "status", "OK", "BUSY", "DEGRADED", "ERROR", "UNKNOWN")
		if m["status"] == nil {
			fail(422, "status is required")
		}
		if m["component_type"] == nil {
			m["component_type"] = "external"
		}
		enum(m, "component_type", "external", "external_loader", "integration")
		dateField(m, "observed_at", false)
		if v, ok := m["ttl_seconds"]; ok && v != nil {
			if n := num(m, "ttl_seconds"); n < 30 || n > 86400 {
				fail(422, "Invalid TTL")
			}
		}
		for _, v := range obj(m, "metrics") {
			if _, ok := v.(float64); !ok {
				fail(422, "Metrics must be numeric")
			}
		}
		return q.component(id, m)
	})
	s.route("GET /api/v1/system/status", false, func(q *request) any {
		return q.systemStatus()
	})
	s.route("POST /api/v1/system/processing/force", true, func(q *request) any {
		return q.forceLLMProcessing()
	})
	s.route("PUT /api/v1/system/processing/pause", true, func(q *request) any {
		return q.setProcessingPaused()
	})
	s.route("POST /api/v1/system/llm-requests/{id}/retry", true, func(q *request) any {
		id, err := strconv.ParseInt(q.r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			fail(422, "Invalid LLM request ID")
		}
		return q.retryTimedOutLLM(id)
	})
	s.route("GET /api/v1/admin/status", false, func(q *request) any {
		ollama := "unavailable"
		cfg := q.llmConfig()
		legacyDefault := q.llmDefaultConnectionID() == "" && str(cfg, "connection_error") != missingDefaultLLM
		legacyCount := 0.0
		if legacyDefault {
			legacyCount = 1
		}
		ctx, cancel := context.WithTimeout(q.Context, 3*time.Second)
		defer cancel()
		base := strings.TrimRight(str(cfg, "base_url"), "/")
		if str(cfg, "connection_error") == missingDefaultLLM {
			base = ""
		}
		path := "/api/version"
		if openAICompatible(str(cfg, "provider")) {
			base = openAIBaseURL(base)
			path = "/models"
		} else {
			base = ollamaBaseURL(base)
		}
		var req *http.Request
		var err error
		if base != "" {
			req, err = http.NewRequestWithContext(ctx, "GET", base+path, nil)
		}
		if req != nil && err == nil {
			if key := str(cfg, "api_key"); key != "" {
				req.Header.Set("Authorization", "Bearer "+key)
			}
			response, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
			if err == nil {
				defer response.Body.Close()
				var v M
				if response.StatusCode == 200 && json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&v) == nil {
					ollama = str(v, "version")
					if ollama == "" {
						ollama = "ok"
					}
				}
			}
		}
		return M{"status": "ready", "time": time.Now().UTC(), "tasks": q.one("SELECT count(*) AS n FROM tasks")["n"], "devices": q.one("SELECT count(*) AS n FROM devices WHERE active")["n"], "sources": q.one("SELECT count(*) AS n FROM communication_sources s WHERE " + dataSourceFilter)["n"], "ollama": ollama, "llm_connections": legacyCount + num(q.one("SELECT count(*) AS n FROM llm_connections"), "n"), "llm_connections_enabled": legacyCount + num(q.one("SELECT count(*) AS n FROM llm_connections WHERE enabled"), "n")}
	})
}

func (q *request) systemStatus() M {
	out := []M{}
	watchdog := q.workerWatchdogComponent()
	sources := q.rows(`SELECT s.*,p.id AS plugin_id,p.enabled AS plugin_enabled,p.package_manifest,p.is_adapter,p.permissions,p.configuration_completed_at,p.runtime_state,p.runtime_error,p.runtime_updated_at FROM communication_sources s
		LEFT JOIN plugin_installations p ON p.source_id=s.id
		WHERE NOT s.configuration_deleted AND (p.id IS NULL OR NOT p.is_template) ORDER BY s.label`)
	measurements := q.sourceMeasurements(sources)
	folders := map[string]M{}
	for _, folder := range q.rows("SELECT * FROM rag_folders") {
		folders[str(folder, "source_id")] = folder
	}
	componentSources := map[string]M{}
	for _, source := range sources {
		id := "source-" + str(source, "id")
		if source["plugin_id"] != nil {
			id = "plugin-" + str(source, "plugin_id")
		}
		componentSources[id] = source
	}
	seen := map[string]bool{}
	special := q.pluginMonitoringComponents(sources)
	for _, source := range sources {
		id := "plugin-" + str(source, "plugin_id")
		if component := special[id]; component != nil {
			out = append(out, component)
			seen[id] = true
		}
	}
	for _, row := range q.rows("SELECT * FROM component_statuses ORDER BY id") {
		id := str(row, "id")
		if id == "worker-main" && watchdog != nil {
			continue // Maintenance completion is not the worker process heartbeat.
		}
		source, isSource := componentSources[id]
		if special[id] != nil {
			continue
		}
		if isSource && str(source, "source_type") == "folder" {
			continue // Folder scans and indexing are authoritative, not mail-loader heartbeats.
		}
		if (str(row, "component_type") == "event_loader" || strings.HasPrefix(id, "plugin-")) && !isSource {
			continue
		}
		if isSource {
			row["label"] = source["label"]
			measurement := measurements[str(source, "id")]
			row["metrics"] = mergeSourceMetrics(obj(row, "metrics"), measurement.Values)
			row["metric_definitions"] = measurement.definitions(obj(row, "metrics"))
			if pluginOnDemandSource(source) {
				row["expires_at"] = nil
				if str(row, "status") == "UNKNOWN" || str(row, "status") == "STALE" {
					row["status"], row["message"] = "OK", "Готов к запросам"
				}
				if str(source, "runtime_state") == "ERROR" {
					row["status"], row["message"] = "ERROR", source["runtime_error"]
				}
			}
			if !boolean(source, "enabled") || (source["plugin_id"] != nil && !boolean(source, "plugin_enabled")) {
				row["status"] = "DISABLED"
				row["message"] = nil
				row["expires_at"] = nil
			}
			seen[id] = true
		}
		out = append(out, q.statusRead(row))
	}
	for _, r := range sources {
		id := "source-" + str(r, "id")
		if r["plugin_id"] != nil {
			id = "plugin-" + str(r, "plugin_id")
		}
		if seen[id] {
			continue
		}
		if str(r, "source_type") == "folder" {
			component := folderStatus(r, folders[str(r, "id")], measurements[str(r, "id")].Values)
			component["metric_definitions"] = measurements[str(r, "id")].Definitions
			out = append(out, component)
			continue
		}
		status := "UNKNOWN"
		if !boolean(r, "enabled") || (r["plugin_id"] != nil && !boolean(r, "plugin_enabled")) {
			status = "DISABLED"
		} else if r["last_error"] != nil {
			status = "ERROR"
		} else if r["last_sync_at"] != nil || pluginOnDemandSource(r) {
			status = "OK"
		}
		componentType := "event_loader"
		if r["plugin_id"] != nil {
			componentType = "external_loader"
		}
		out = append(out, M{"id": id, "label": r["label"], "component_type": componentType, "status": status,
			"message": r["last_error"], "metrics": mergeSourceMetrics(nil, measurements[str(r, "id")].Values),
			"metric_definitions": measurements[str(r, "id")].Definitions,
			"observed_at":        r["updated_at"], "expires_at": nil})
	}
	out = append(out, q.processingStatus(), q.semaphoreStatus())
	if watchdog != nil {
		worker := pick(watchdog, "status", "message", "observed_at", "expires_at")
		worker["id"], worker["label"], worker["component_type"] = "worker-main", "Фоновая обработка", "worker"
		worker["metrics"] = M{}
		out = append(out, worker, watchdog)
	}
	out = append(out, q.modelStatuses()...)
	if gateway := q.server.gatewayComponent(); gateway != nil {
		out = append(out, gateway)
	}
	overall := "OK"
	for _, c := range out {
		if componentSeverity(c) > componentSeverity(M{"status": overall}) {
			overall = str(c, "status")
		}
	}
	return M{"new_counts": q.newObjectCounts(), "overall_status": overall, "generated_at": time.Now().UTC(), "components": out, "llm_metrics": q.llmMetrics(), "llm_recent": q.llmRecent(), "llm_token_usage": q.llmTokenUsage(), "document_analyses": q.documentAnalysisStatus(), "analysis_runs": q.analysisRunStatus()}
}

func folderStatus(source, folder, metrics M) M {
	status := "OK"
	var message any
	observed := folder["scanned_at"]
	if observed == nil {
		observed = source["created_at"]
	}
	switch {
	case !boolean(source, "enabled") || !boolean(folder, "enabled"):
		status = "DISABLED"
	case str(folder, "error") != "":
		status, message = "ERROR", folder["error"]
	case folder["scanned_at"] == nil:
		status, message = "BUSY", "Ожидает первого обхода папки"
	case num(metrics, "source_documents_pending") > 0:
		status, message = "BUSY", "Документы ожидают индексации"
	case num(metrics, "source_documents_failed") > 0:
		// A rejected document analysis is not a source/service outage. Keep
		// errors in queue diagnostics without promising an unscheduled retry.
		message = fmt.Sprintf("Проиндексировано документов: %.0f из %.0f", num(metrics, "source_documents_indexed"), num(metrics, "source_documents"))
	}
	return M{"id": "source-" + str(source, "id"), "label": source["label"],
		"component_type": "event_loader", "status": status, "message": message,
		"metrics": metrics, "observed_at": observed, "expires_at": nil}
}

func (q *request) analysisRunStatus() []M {
	return limitCompletedAnalyses(q.rows(`SELECT r.scope_id,r.purpose,r.subject,r.current_stage,r.current_key,r.status,r.updated_at,
		(SELECT count(*) FROM llm_analysis_steps s WHERE s.scope_id=r.scope_id
		AND (s.purpose=r.purpose OR s.purpose=r.purpose||'_notes'
		OR (r.purpose='meeting_summary' AND s.purpose='meeting_summary_facts'))
		AND NOT (s.result ? '_stream_draft')) AS completed_steps,
		(SELECT coalesce(sum(length(s.result->>'_stream_draft')),0) FROM llm_analysis_steps s
		 WHERE s.scope_id=r.scope_id AND s.purpose=r.purpose AND s.stage='result'
		 AND s.item_key=r.current_key AND s.result ? '_stream_draft') AS draft_characters
		FROM llm_analysis_runs r WHERE r.updated_at>now()-interval '7 days'
		ORDER BY CASE WHEN r.status='running' THEN 0 WHEN r.status='retry_waiting' THEN 1 ELSE 2 END,
		r.updated_at DESC LIMIT 100`))
}

func (q *request) documentAnalysisStatus() []M {
	return limitCompletedAnalyses(q.rows(`SELECT r.event_id,r.reference,r.title,r.total_notes,r.current_stage,r.current_key,
		r.status,e.analysis_state AS event_state,r.updated_at,
		(SELECT count(*) FROM external_document_analysis_steps s
			WHERE s.event_id=r.event_id AND s.reference=r.reference AND s.content_hash=r.content_hash
			AND s.stage='notes' AND position('.' in s.item_key)=0) AS notes_completed,
		(SELECT count(*) FROM external_document_analysis_steps s
			WHERE s.event_id=r.event_id AND s.reference=r.reference AND s.content_hash=r.content_hash
			AND s.stage='merge') AS merges_completed,
		(SELECT count(*) FROM external_document_analysis_steps s
			WHERE s.event_id=r.event_id AND s.reference=r.reference AND s.content_hash=r.content_hash
			AND s.stage='result') AS result_completed,
		(SELECT coalesce(sum(length(s.result)),0) FROM external_document_analysis_steps s
		 WHERE s.event_id=r.event_id AND s.reference=r.reference AND s.content_hash=r.content_hash
		 AND s.stage='draft.result' AND s.item_key=r.current_key) AS draft_characters
		FROM external_document_analysis_runs r
		JOIN communication_events e ON e.id=r.event_id
		WHERE e.analysis_state IN ('PENDING','PROCESSING') OR r.updated_at>now()-interval '7 days'
		ORDER BY CASE WHEN e.analysis_state='PROCESSING' THEN 0
			WHEN e.analysis_state='PENDING' THEN 1 ELSE 2 END,r.updated_at DESC LIMIT 100`))
}

func limitCompletedAnalyses(rows []M) []M {
	visible := make([]M, 0, len(rows))
	completed := 0
	for _, row := range rows {
		if str(row, "status") == "completed" {
			completed++
			if completed > 3 {
				continue
			}
		}
		visible = append(visible, row)
	}
	return visible
}

func mergeSourceMetrics(reported, persisted M) M {
	metrics := M{}
	for key, value := range reported {
		metrics[key] = value
	}
	for key, value := range persisted {
		metrics[key] = value
	}
	return metrics
}

func componentSeverity(component M) int {
	status := str(component, "status")
	if status == "UNKNOWN" && (str(component, "component_type") == "event_loader" ||
		str(component, "component_type") == "external_loader") {
		return 0 // An empty or not-yet-polled source is not a failure.
	}
	return map[string]int{"OK": 0, "DISABLED": 0, "BUSY": 1, "UNKNOWN": 2,
		"DEGRADED": 3, "STALE": 3, "ERROR": 4}[status]
}

// Reuse snapshots across sockets. A slow refresh must not disconnect every
// browser tab while the previous snapshot is still recent enough to display.
func (s *Server) statusSnapshot(ctx context.Context) (M, error) {
	s.live.statusMu.Lock()
	snapshot := s.live.statusSnapshot
	age := time.Since(s.live.statusAt)
	if snapshot != nil && age < time.Second {
		s.live.statusMu.Unlock()
		return snapshot, nil
	}
	if s.live.statusRefreshing {
		done := s.live.statusRefreshDone
		s.live.statusMu.Unlock()
		if snapshot != nil && age < 30*time.Second {
			return snapshot, nil
		}
		select {
		case <-done:
			s.live.statusMu.Lock()
			updated, refreshErr := s.live.statusSnapshot, s.live.statusRefreshErr
			s.live.statusMu.Unlock()
			return updated, refreshErr
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	s.live.statusRefreshing = true
	s.live.statusRefreshDone = make(chan struct{})
	if snapshot != nil && age < 30*time.Second {
		s.live.statusMu.Unlock()
		go func() {
			refreshCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = s.refreshStatusSnapshot(refreshCtx)
		}()
		return snapshot, nil
	}
	s.live.statusMu.Unlock()
	return s.refreshStatusSnapshot(ctx)
}

func (s *Server) refreshStatusSnapshot(ctx context.Context) (M, error) {
	var snapshot M
	_, err := s.job(ctx, func(q *request) bool { snapshot = q.systemStatus(); return false })
	s.live.statusMu.Lock()
	if err == nil {
		s.live.statusSnapshot = snapshot
		s.live.statusAt = time.Now()
	}
	s.live.statusRefreshErr = err
	s.live.statusRefreshing = false
	close(s.live.statusRefreshDone)
	s.live.statusRefreshDone = nil
	s.live.statusMu.Unlock()
	return snapshot, err
}

func (q *request) processingStatus() M {
	metrics := M{}
	queued, stuck := 0.0, 0.0
	for key, value := range q.ragQueueStatus() {
		metrics[key] = value
	}
	queued += num(metrics, "rag_pending") + num(metrics, "rag_processing") + num(metrics, "rag_retry_waiting") + num(metrics, "rag_files_pending") + num(metrics, "rag_files_processing")
	for _, spec := range [][3]string{{"events", "communication_events", "analysis_state"}, {"chat", "chat_requests", "status"}, {"contexts", "meeting_contexts", "status"}} {
		counts := q.rows("SELECT " + spec[2] + " AS status,count(*) AS count FROM " + spec[1] + " GROUP BY " + spec[2])
		for _, state := range []string{"PENDING", "PROCESSING", "FAILED"} {
			count := 0.0
			for _, row := range counts {
				if row["status"] == state {
					count = num(row, "count")
				}
			}
			metrics[spec[0]+"_"+strings.ToLower(state)] = count
			if state != "FAILED" {
				queued += count
			}
		}
		column := "started_at"
		if spec[0] == "events" {
			column = "updated_at"
		}
		stuckSQL := "SELECT count(*) AS count FROM " + spec[1] + " WHERE " + spec[2] + "='PROCESSING' AND " + column + "<now()-interval '15 minutes'"
		if spec[0] == "events" {
			// A resumed process can remain queued behind other work. Its source
			// still says PROCESSING, but queue age is not execution inactivity.
			stuckSQL += ` AND NOT EXISTS (SELECT 1 FROM wf_runs r
				WHERE r.id=communication_events.wf_run_id AND r.mode='live' AND r.state='PENDING'
				AND NOT EXISTS (SELECT 1 FROM wf_steps s WHERE s.run_id=r.id AND s.state='RUNNING'))`
		}
		stuck += num(q.one(stuckSQL), "count")
	}
	stats := q.one(`SELECT count(*) AS events_total,
 count(*) FILTER (WHERE analysis_state='COMPLETED') AS events_completed,
 count(*) FILTER (WHERE analysis_state IN ('COMPLETED','IGNORED','SKIPPED','FAILED','CANCELLED')) AS events_finished,
 count(*) FILTER (WHERE analysis_state IN ('IGNORED','SKIPPED')) AS events_excluded,
 count(*) FILTER (WHERE analysis_state='CANCELLED') AS events_cancelled,
 count(*) FILTER (WHERE analysis_state='COMPLETED' AND analyzed_at>=now()-interval '15 minutes' AND analyzed_at<=now()) AS events_completed_last_15m
 FROM communication_events`)
	for key, value := range stats {
		metrics[key] = value
	}
	metrics["events_rate_per_minute"] = num(stats, "events_completed_last_15m") / 15
	metrics["events_retry_waiting"] = q.one("SELECT count(*) AS n FROM communication_events WHERE analysis_state='PENDING' AND next_analysis_at>now()")["n"]
	focused := q.one(`SELECT count(*) FILTER (WHERE analysis_result::jsonb->'task_extraction'->>'status'='PENDING') AS pending,
		count(*) FILTER (WHERE analysis_result::jsonb->'task_extraction'->>'status'='PENDING'
			AND analysis_result::jsonb->'task_extraction'->>'error' IS NOT NULL) AS retry_waiting
		FROM communication_events WHERE analysis_state='COMPLETED'`)
	metrics["task_checks_pending"] = focused["pending"]
	metrics["task_checks_retry_waiting"] = focused["retry_waiting"]
	queued += num(focused, "pending")
	topics := q.one(`WITH topic_work AS (
        SELECT t.*,stats.message_count,stats.expected_version,stats.is_chat,stats.pending_messages,
          NOT EXISTS(SELECT 1 FROM communication_sources source WHERE source.id=t.source_id AND source.sync_in_progress) AS ready
        FROM conversation_threads t CROSS JOIN LATERAL (` + threadSummaryStatisticsSQL + `) stats)
        SELECT count(*) FILTER(WHERE topic_summary_status='PROCESSING' AND message_count>0) AS processing,
          count(*) FILTER(WHERE ready AND topic_summary_status<>'PROCESSING' AND message_count>0 AND
           (topic_summary_target_version IS DISTINCT FROM expected_version OR topic_summary_target_count IS DISTINCT FROM message_count OR
            (topic_summary_status='READY' AND pending_messages) OR
 (topic_summary_status='CANCELLED' AND ` + threadCancelledNewDataSQL("topic_work") + `) OR
            (topic_summary_status IN ('PENDING','FAILED') AND topic_summary_attempts<3 AND (topic_summary_retry_at IS NULL OR topic_summary_retry_at<=now())))) AS pending,
          count(*) FILTER(WHERE ready AND topic_summary_status='FAILED' AND topic_summary_retry_at>now() AND topic_summary_attempts<3 AND message_count>0) AS retry_waiting,
          count(*) FILTER(WHERE topic_summary_status='PROCESSING' AND updated_at<now()-interval '30 minutes') AS stuck FROM topic_work`)

	metrics["topics_pending"] = topics["pending"]
	metrics["topics_processing"] = topics["processing"]
	metrics["topics_retry_waiting"] = topics["retry_waiting"]
	queued += num(topics, "pending") + num(topics, "processing")
	stuck += num(topics, "stuck")
	llm := q.one(`SELECT count(*) FILTER (WHERE phase='waiting') AS waiting,
		count(*) FILTER (WHERE phase='running') AS running
		FROM llm_recent_requests WHERE outcome='pending' AND started_at>=now()-interval '1 hour'`)
	metrics["llm_waiting"] = llm["waiting"]
	metrics["llm_running"] = llm["running"]
	metrics["llm_active"] = num(llm, "waiting") + num(llm, "running")
	metrics["tasks_active"] = q.one("SELECT count(*) AS n FROM tasks WHERE status NOT IN ('COMPLETED','CANCELLED')")["n"]
	metrics["stuck"] = stuck
	metrics["paused"] = 0
	status := "OK"
	var message any
	// Record old processing entries for diagnostics. Their age alone does not
	// establish a failure or provide an action for the user.
	if queued > 0 || stuck > 0 {
		status = "BUSY"
		message = "Очереди обрабатываются"
	}
	if q.processingPaused() {
		metrics["paused"] = 1
		status = "OK"
		message = "Обработка приостановлена"
	}
	return M{"id": "processing", "label": "Обработка", "component_type": "processing", "status": status, "message": message, "metrics": metrics, "observed_at": time.Now(), "expires_at": nil}
}
func (q *request) semaphoreStatus() M {
	capacity := int(num(obj(q.settings(), "llm"), "max_parallel_requests"))
	if capacity < 1 {
		capacity = 1
	}
	queues := map[string]int{telemetryConnectionID(q.llmConfig()): capacity}
	for _, row := range q.rows("SELECT id FROM llm_connections WHERE enabled") {
		cfg, err := q.llmConnection(str(row, "id"))
		if err == nil {
			queues[str(row, "id")] = max(1, int(num(cfg, "max_parallel_requests")))
		}
	}
	bases, capacities := []int64{}, []int64{}
	capacity = 0
	for id, slots := range queues {
		bases = append(bases, llmConnectionLockBase(id))
		capacities = append(capacities, int64(slots))
		capacity += slots
	}
	metrics := q.one(`SELECT count(*) FILTER(WHERE granted) AS in_use FROM pg_locks l
 WHERE locktype='advisory' AND objsubid=1 AND EXISTS(
 SELECT 1 FROM unnest($1::bigint[],$2::bigint[]) AS queue(base,slots)
 WHERE l.classid::bigint::numeric*4294967296+l.objid::bigint BETWEEN queue.base AND queue.base+queue.slots-1)`, bases, capacities)
	metrics["waiting"] = q.one("SELECT count(*) AS n FROM llm_recent_requests WHERE outcome='pending' AND phase='waiting' AND lease_until>clock_timestamp()")["n"]
	metrics["capacity"] = capacity
	metrics["interactive_ready"] = q.one("SELECT count(*) AS n FROM chat_requests WHERE status='PENDING' AND (next_attempt_at IS NULL OR next_attempt_at<=now())")["n"]
	status := "OK"
	if num(metrics, "in_use")+num(metrics, "waiting") > 0 {
		status = "BUSY"
	}
	return M{"id": "ollama-semaphore", "label": "Семафор LLM", "component_type": "semaphore", "status": status, "message": nil, "metrics": metrics, "observed_at": time.Now(), "expires_at": nil}
}
func (q *request) llmStatus() M {
	cfg, _ := q.llmConnection("default")
	return q.server.llmConnectionStatus(q.Context, cfg, "LLM", true)
}

func (q *request) modelStatuses() []M {
	type probe struct {
		cfg     M
		label   string
		enabled bool
	}
	probes := []probe{}
	if q.llmDefaultConnectionID() == "" {
		cfg, _ := q.llmConnection("default")
		if str(cfg, "connection_error") != missingDefaultLLM {
			probes = append(probes, probe{cfg: cfg, label: "LLM", enabled: true})
		}
	}
	for _, row := range q.rows("SELECT id,label,provider,base_url,model,enabled FROM llm_connections ORDER BY label,id") {
		config := copyMap(row)
		config["connection_id"] = row["id"]
		if boolean(row, "enabled") {
			config, _ = q.llmConnection(str(row, "id"))
		}
		probes = append(probes, probe{cfg: config, label: "LLM · " + str(row, "label"), enabled: boolean(row, "enabled")})
	}
	extra := 0
	embeddingContext := q.ragContext()
	if embeddingFromContext(embeddingContext).endpoint != "" {
		extra = 1
	}
	results := make([]M, len(probes)+extra)
	slots := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, p := range probes {
		wg.Add(1)
		go func(i int, p probe) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = q.server.llmConnectionStatus(q.Context, p.cfg, p.label, p.enabled)
		}(i, p)
	}
	if extra > 0 {
		wg.Add(1)
		go func() { defer wg.Done(); results[len(probes)] = embeddingComponent(embeddingContext) }()
	}
	wg.Wait()
	speeds := q.llmGenerationSpeeds()
	for _, component := range results {
		if component["component_type"] == "llm" {
			metrics := obj(component, "metrics")
			if speed := speeds[llmGenerationKey(component)]; speed != nil {
				metrics["avg_tokens_per_second"] = speed["avg_tokens_per_second"]
				metrics["avg_tokens_per_second_estimated"] = 0
				if boolean(speed, "avg_tokens_per_second_estimated") {
					metrics["avg_tokens_per_second_estimated"] = 1
				}
			}
		}
	}
	return results
}

func (s *Server) llmConnectionStatus(parent context.Context, cfg M, label string, enabled bool) M {
	started := time.Now()
	componentID := "llm-" + llmConnectionID(cfg)
	if llmConnectionID(cfg) == "default" {
		componentID = "ollama"
	}
	definitions := []sourceMetricDefinition{
		{Key: "avg_tokens_per_second", Label: "Средняя скорость (24 ч)", Format: "number", Unit: "токенов/с", Summary: true, ShowUnknown: true},
		{Key: "latency_ms", Label: "Задержка API", Format: "integer", Unit: "мс", Summary: true},
		{Key: "model_count", Label: "Моделей в API", Format: "integer", Summary: true},
		{Key: "consecutive_failures", Label: "Ошибок подряд", Format: "integer", Summary: true},
	}
	component := M{"id": componentID, "label": label + " · " + str(cfg, "model"), "component_type": "llm", "connection_id": llmConnectionID(cfg), "model": cfg["model"], "provider": cfg["provider"], "metric_definitions": definitions, "observed_at": time.Now(), "expires_at": nil}
	if !enabled {
		component["status"] = "DISABLED"
		component["message"] = nil
		component["metrics"] = M{}
		return component
	}
	status := "ERROR"
	message := "LLM недоступен"
	metrics := M{}
	base := strings.TrimRight(str(cfg, "base_url"), "/")
	path := "/api/tags"
	field := "models"
	id := "name"
	if openAICompatible(str(cfg, "provider")) {
		base = openAIBaseURL(base)
		path = "/models"
		field = "data"
		id = "id"
	} else {
		base = ollamaBaseURL(base)
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", base+path, nil)
	if err == nil {
		if key := str(cfg, "api_key"); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		response, err := (&http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		if err == nil {
			defer response.Body.Close()
			var body M
			if response.StatusCode == 200 && json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body) == nil {
				names := stringSet{}
				items, _ := body[field].([]any)
				for _, item := range items {
					if m, ok := item.(map[string]any); ok {
						names[str(m, id)] = true
					}
				}
				metrics["model_count"] = len(names)
				expected := str(cfg, "model")
				if names[expected] || (cfg["provider"] == "ollama" && !strings.Contains(expected, ":") && names[expected+":latest"]) {
					status = "OK"
					message = "API модели доступен"
				} else {
					status = "DEGRADED"
					message = "Выбранная модель отсутствует в списке доступных моделей"
				}
			}
		}
	}
	metrics["latency_ms"] = time.Since(started).Milliseconds()
	status, message, failures := s.llmHealth.observeProbe(cfg, status, message)
	metrics["consecutive_failures"] = failures
	component["status"], component["message"], component["metrics"] = status, message, metrics
	return component
}
