package selfdiag

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	support "github.com/mumg/ai_secretary/windows/diagnostics"
	"io"
	"sort"
	"sync"
	"time"
)

var defaults = []string{"database", "queues", "processing", "rag", "llm", "sources", "plugins", "system"}

type session struct {
	release          func()
	id, owner        string
	host             Host
	ctx              context.Context
	cancel           context.CancelFunc
	deadline, retain time.Time
	checks, logs     int
	repeats          map[string]int
	requests         map[string]replay
	slots            chan struct{}
}
type replay struct {
	fingerprint string
	reply       Reply
}
type job struct {
	done    chan struct{}
	owner   string
	session *session
	cancel  context.CancelFunc
	reply   Reply
	expires time.Time
}
type savedSnapshot struct {
	owner string
	value *Snapshot
}
type cursor struct {
	host              Host
	owner, kind, role string
	revision          uint64
	offset            int
	expires           time.Time
}
type Engine struct {
	closed    bool
	mu        sync.Mutex
	options   Options
	sessions  map[string]*session
	active    *session
	jobs      map[string]*job
	snapshots map[string]savedSnapshot
	cursors   map[string]cursor
}

func New(options Options) *Engine {
	d := DefaultLimits()
	l := options.Limits
	if l.Checks > 0 {
		d.Checks = min(l.Checks, d.Checks)
	}
	if l.LogPages > 0 {
		d.LogPages = min(l.LogPages, d.LogPages)
	}
	if l.SessionSeconds > 0 {
		d.SessionSeconds = min(l.SessionSeconds, d.SessionSeconds)
	}
	if l.Parallel > 0 {
		d.Parallel = min(l.Parallel, d.Parallel)
	}
	if l.SnapshotSeconds > 0 {
		d.SnapshotSeconds = min(l.SnapshotSeconds, d.SnapshotSeconds)
	}
	if l.RetentionSeconds > 0 {
		d.RetentionSeconds = min(l.RetentionSeconds, d.RetentionSeconds)
	}
	options.Limits = d
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Engine{options: options, sessions: map[string]*session{}, jobs: map[string]*job{}, snapshots: map[string]savedSnapshot{}, cursors: map[string]cursor{}}
}
func opaque() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("diagnostic randomness unavailable")
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}
func failure(status, reason string) Reply { return Reply{Version: 1, Status: status, Reason: reason} }
func (e *Engine) now() time.Time          { return e.options.Now().UTC() }
func (e *Engine) audit(event string, value any) (recorded bool) {
	defer func() {
		if recover() != nil {
			recorded = false
		}
	}()
	return e.options.Audit != nil && e.options.Audit.Append(event, value) == nil
}
func (e *Engine) allowed(owner string) (allowed bool) {
	defer func() {
		if recover() != nil {
			allowed = false
		}
	}()
	return owner != "" && e.options.Allowed != nil && e.options.Allowed(owner)
}
func (e *Engine) cleanup() {
	now := e.now()
	for key, s := range e.sessions {
		if !now.Before(s.deadline) {
			s.close()
			if e.active == s {
				e.active = nil
			}
		}
		if !now.Before(s.retain) {
			s.close()
			if e.active == s {
				e.active = nil
			}
			delete(e.sessions, key)
		}
	}
	for id, j := range e.jobs {
		if !now.Before(j.expires) {
			j.cancel()
			delete(e.jobs, id)
		}
	}
	for id, s := range e.snapshots {
		if !now.Before(s.value.ExpiresAt) {
			delete(e.snapshots, id)
		}
	}
	for id, c := range e.cursors {
		if !now.Before(c.expires) {
			delete(e.cursors, id)
		}
	}
}
func (e *Engine) Revoke(owner string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if s := e.sessions[owner]; s != nil {
		s.close()
		delete(e.sessions, owner)
		if e.active == s {
			e.active = nil
		}
	}
	for id, j := range e.jobs {
		if j.owner == owner {
			j.cancel()
			delete(e.jobs, id)
		}
	}
	for id, s := range e.snapshots {
		if s.owner == owner {
			delete(e.snapshots, id)
		}
	}
	for id, c := range e.cursors {
		if c.owner == owner {
			delete(e.cursors, id)
		}
	}
}

// Execute returns immediately for checks and logs. No workflow transaction or LLM
// call is held while a host probe runs. Request keys come from the executor.
func (e *Engine) Execute(ctx context.Context, owner, key string, r Request) (out Reply) {
	raw, _ := json.Marshal(r)
	if _, err := Parse(raw); err != nil {
		return failure("invalid_request", "invalid_arguments")
	}
	started := time.Now()
	defer func() {
		record := map[string]any{"action": r.Action, "status": out.Status, "reason_code": out.Reason, "duration_ms": time.Since(started).Milliseconds()}
		if out.DiagnosticID != "" {
			record["diagnostic_id"] = out.DiagnosticID
		}
		if out.JobID != "" {
			record["job_id"] = out.JobID
		}
		if !e.audit("diagnostic_action_result", record) {
			e.Revoke(owner)
			out = failure("denied", "audit_unavailable")
		}
	}()
	if !e.allowed(owner) {
		e.Revoke(owner)
		e.audit("diagnostic_denied", map[string]string{"reason_code": "permission_denied"})
		return failure("permission_denied", "permission_denied")
	}
	if !e.audit("diagnostic_action", map[string]string{"action": r.Action}) {
		return failure("denied", "audit_unavailable")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cleanup()
	if e.closed {
		return failure("denied", "executor_closed")
	}
	if r.Action == "poll" || r.Action == "cancel" {
		j := e.jobs[r.JobID]
		if j == nil {
			return failure("unavailable", "job_expired")
		}
		if j.owner != owner {
			return failure("permission_denied", "permission_denied")
		}
		if r.Action == "cancel" && j.reply.State != "completed" && j.reply.State != "timed_out" {
			j.cancel()
			j.reply.State = "cancelled"
			j.reply.Status = "unavailable"
			j.reply.Reason = "cancelled"
		}
		return j.reply
	}
	host := e.options.Host(owner)
	if s := e.sessions[owner]; s != nil {
		host = s.host
	}
	catalog, err := host.Catalog(ctx)
	if err != nil {
		return failure("unavailable", "catalog_unavailable")
	}
	if len(e.cursors) >= 1024 {
		return failure("unavailable", "cursor_limit")
	}
	if r.Action == "capabilities" {
		return e.capabilities(owner, r, catalog)
	}
	s := e.sessions[owner]
	if s == nil {
		if e.active != nil {
			return failure("unavailable", "diagnostic_busy")
		}
		release := func() {}
		if e.options.Lease != nil {
			var err error
			release, err = e.options.Lease()
			if err != nil {
				if errors.Is(err, ErrLeaseBusy) {
					return failure("unavailable", "diagnostic_busy")
				}
				return failure("denied", "lease_unavailable")
			}
		}
		now := e.now()
		deadline := now.Add(time.Duration(e.options.Limits.SessionSeconds) * time.Second)
		sessionCtx, cancel := context.WithTimeout(context.Background(), time.Duration(e.options.Limits.SessionSeconds)*time.Second)
		s = &session{release: release, id: opaque(), owner: owner, host: host, ctx: sessionCtx, cancel: cancel, deadline: deadline, retain: now.Add(time.Duration(e.options.Limits.RetentionSeconds) * time.Second), repeats: map[string]int{}, requests: map[string]replay{}, slots: make(chan struct{}, e.options.Limits.Parallel)}
		e.sessions[owner] = s
		e.active = s
		go e.watchSession(s)
		go func() {
			<-s.ctx.Done()
			if s.release != nil {
				s.release()
			}
		}()
		time.AfterFunc(time.Duration(e.options.Limits.RetentionSeconds)*time.Second, func() { e.mu.Lock(); defer e.mu.Unlock(); e.cleanup() })
	}
	fingerprintBytes, _ := json.Marshal(r)
	fingerprint := string(fingerprintBytes)
	if key != "" {
		if old, ok := s.requests[key]; ok {
			if old.fingerprint != fingerprint {
				return failure("invalid_request", "request_id_conflict")
			}
			return old.reply
		}
	}
	if !e.now().Before(s.deadline) {
		return failure("unavailable", "session_deadline")
	}
	var selected []Definition
	var baseline, current *Snapshot
	var logCursor cursor
	switch r.Action {
	case "snapshot":
		ids := r.CheckIDs
		if len(ids) == 0 {
			ids = defaults
		}
		if len(ids) > 20 {
			return failure("invalid_request", "too_many_checks")
		}
		selected, err = selectChecks(catalog, ids)
		if err != nil {
			return failure("invalid_request", "unknown_or_active_check")
		}
	case "check":
		var found bool
		for _, d := range catalog.Checks {
			if d.StableID != "" && d.StableID == r.CheckID && r.Target == 0 {
				d.ID, d.Target = d.StableID, 0
			}
			if d.ID == r.CheckID && d.Target == r.Target {
				selected = []Definition{d}
				found = true
				break
			}
		}
		if !found {
			return failure("invalid_request", "unknown_check")
		}
		if r.Target > 0 && r.CatalogRevision != catalog.Revision {
			return failure("invalid_request", "catalog_revision_changed")
		}
		selected = withDependencies(catalog, selected)
	case "compare":
		saved, ok := e.snapshots[r.BaselineID]
		if !ok {
			return failure("unavailable", "snapshot_expired")
		}
		if saved.owner != owner {
			return failure("permission_denied", "permission_denied")
		}
		baseline = saved.value
		if r.CurrentID != "" {
			other, ok := e.snapshots[r.CurrentID]
			if !ok {
				return failure("unavailable", "snapshot_expired")
			}
			if other.owner != owner {
				return failure("permission_denied", "permission_denied")
			}
			current = other.value
			if !compatible(baseline, current) {
				return failure("invalid_request", "incompatible_snapshots")
			}
		} else {
			if baseline.CatalogRevision != catalog.Revision {
				return failure("invalid_request", "catalog_revision_changed")
			}
			ids := []string{}
			for _, o := range baseline.Checks {
				if o.Target != 0 {
					return failure("invalid_request", "active_baseline")
				}
				ids = append(ids, o.ID)
			}
			selected, err = selectChecks(catalog, ids)
			if err != nil {
				return failure("invalid_request", "active_baseline")
			}
		}
	case "logs":
		valid := false
		for _, role := range catalog.LogRoles {
			if r.Role == role {
				valid = true
			}
		}
		if !valid {
			return failure("invalid_request", "unknown_log_role")
		}
		if r.Cursor != "" {
			var ok bool
			logCursor, ok = e.cursors[r.Cursor]
			if !ok {
				return failure("unavailable", "cursor_expired")
			}
			if logCursor.owner != owner {
				return failure("permission_denied", "permission_denied")
			}
			if logCursor.kind != "logs" || logCursor.role != r.Role {
				return failure("invalid_request", "invalid_cursor")
			}
		}
		if s.logs >= e.options.Limits.LogPages {
			return failure("unavailable", "log_budget_exhausted")
		}
		s.logs++
	default:
		return failure("invalid_request", "invalid_action")
	}
	// Reserve the entire job before starting it. Retries and dependencies are real
	// checks; a refused job cannot partially spend or bypass the session budget.
	if s.checks+len(selected) > e.options.Limits.Checks {
		return failure("unavailable", "check_budget_exhausted")
	}
	counts := map[string]int{}
	for _, d := range selected {
		id := checkKey(d.ID, d.Target)
		if d.StableID != "" {
			id = d.StableID
		}
		counts[id]++
		allowedCalls := max(1, min(d.MaxCalls, e.options.Limits.Checks))
		if d.Kind == "probe" {
			allowedCalls = min(allowedCalls, 2)
		}
		if s.repeats[id]+counts[id] > allowedCalls {
			return failure("denied", "check_rate_limited")
		}
	}
	for id, count := range counts {
		s.repeats[id] += count
	}
	s.checks += len(selected)
	id := opaque()
	jobCtx, cancel := context.WithCancel(s.ctx)
	expiry := e.now().Add(time.Duration(e.options.Limits.RetentionSeconds) * time.Second)
	reply := Reply{Version: 1, Status: "ok", Reason: "scheduled", DiagnosticID: s.id, JobID: id, State: "queued", ExpiresAt: &expiry, RetryAfterMS: 500}
	j := &job{done: make(chan struct{}), owner: owner, session: s, cancel: cancel, reply: reply, expires: expiry}
	e.jobs[id] = j
	if expiry.After(s.retain) {
		s.retain = expiry
	}
	e.expireAt(expiry)
	if key != "" {
		s.requests[key] = replay{fingerprint, reply}
	}

	go func() {
		defer close(j.done)
		defer cancel()
		e.run(jobCtx, j, r, catalog, selected, baseline, current, logCursor)
	}()
	return reply
}

// ExecuteAndWait is the tool boundary. The executor owns the work until it
// finishes or its caller stops. A replay joins the same job by operation key.
func (e *Engine) ExecuteAndWait(ctx context.Context, owner, key string, r Request) Reply {
	if ctx.Err() != nil {
		return failure("unavailable", "cancelled")
	}
	reply := e.Execute(ctx, owner, key, r)
	if reply.Catalog != nil {
		for i := range reply.Catalog.Checks {
			d := &reply.Catalog.Checks[i]
			if d.StableID != "" {
				d.ID, d.Target, d.SourceSlot = d.StableID, 0, 0
			}
		}
	}
	if reply.JobID == "" || (reply.State != "queued" && reply.State != "running") {
		return reply
	}
	e.mu.Lock()
	j := e.jobs[reply.JobID]
	e.mu.Unlock()
	if j == nil || j.owner != owner {
		return failure("unavailable", "job_expired")
	}
	select {
	case <-ctx.Done():
		j.cancel()
		return failure("unavailable", "cancelled")
	case <-j.done:
	}
	if !e.allowed(owner) {
		return failure("permission_denied", "permission_denied")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.jobs[reply.JobID] != j {
		return failure("unavailable", "job_expired")
	}
	result := j.reply
	result.JobID, result.RetryAfterMS = "", 0
	return result
}

func (e *Engine) capabilities(owner string, r Request, c Catalog) Reply {
	c.ToolVersion = 1
	c.Permissions = DiagnosticPermissions{Read: true, Repairs: false}
	offset := 0
	if r.Cursor != "" {
		cur, ok := e.cursors[r.Cursor]
		if !ok {
			return failure("unavailable", "cursor_expired")
		}
		if cur.owner != owner {
			return failure("permission_denied", "permission_denied")
		}
		if cur.kind != "catalog" || cur.revision != c.Revision {
			return failure("invalid_request", "catalog_revision_changed")
		}
		offset = cur.offset
	}
	total := len(c.Checks)
	end := min(offset+20, total)
	if offset > total {
		return failure("invalid_request", "invalid_cursor")
	}
	c.Checks = append([]Definition{}, c.Checks[offset:end]...)
	reply := Reply{Version: 1, Status: "ok", Reason: "capabilities", Catalog: &c, Limits: &e.options.Limits}
	if end < total {
		id := opaque()
		e.cursors[id] = cursor{owner: owner, kind: "catalog", revision: c.Revision, offset: end, expires: e.now().Add(time.Duration(e.options.Limits.RetentionSeconds) * time.Second)}
		e.expireAt(e.cursors[id].expires)
		reply.NextCursor = id
	}
	return bounded(reply)
}
func checkKey(id string, target int) string { return fmt.Sprintf("%s:%d", id, target) }
func selectChecks(c Catalog, ids []string) ([]Definition, error) {
	selected := []Definition{}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return nil, fmt.Errorf("duplicate")
		}
		seen[id] = true
		found := false
		for _, d := range c.Checks {
			if d.ID == id && d.Target == 0 && d.Kind == "passive" {
				selected = append(selected, d)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown")
		}
	}
	return withDependencies(c, selected), nil
}
func withDependencies(c Catalog, selected []Definition) []Definition {
	out := []Definition{}
	seen := map[string]bool{}
	var add func(Definition)
	add = func(d Definition) {
		key := checkKey(d.ID, d.Target)
		if seen[key] {
			return
		}
		seen[key] = true
		for _, id := range d.Dependencies {
			for _, dep := range c.Checks {
				if dep.ID == id && dep.Target == 0 && dep.Kind == "passive" {
					add(dep)
					break
				}
			}
		}
		out = append(out, d)
	}
	for _, d := range selected {
		add(d)
	}
	return out
}
func bounded(reply Reply) Reply {
	b, err := json.Marshal(reply)
	if err != nil || len(b) > 64<<10 {
		return failure("unavailable", "response_limit")
	}
	return reply
}
func (e *Engine) run(ctx context.Context, j *job, r Request, c Catalog, defs []Definition, baseline, current *Snapshot, cur cursor) {
	defer func() {
		if recover() != nil {
			e.finish(j, failure("unavailable", "check_unavailable"))
		}
	}()
	e.mu.Lock()
	if j.reply.State == "cancelled" {
		e.mu.Unlock()
		return
	}
	j.reply.State = "running"
	e.mu.Unlock()
	reply := Reply{Version: 1, Status: "ok", Reason: "completed", State: "completed"}
	if r.Action == "logs" {
		select {
		case j.session.slots <- struct{}{}:
			defer func() { <-j.session.slots }()
		case <-ctx.Done():
			e.finish(j, failure("unavailable", "cancelled"))
			return
		}
		logCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if !e.allowed(j.owner) {
			e.Revoke(j.owner)
			return
		}
		logHost := cur.host
		if logHost == nil {
			logHost = e.options.Host(j.owner)
		}
		page, err := logHost.Logs(logCtx, r.Role, cur.offset)
		if err != nil {
			reply = failure("unavailable", "logs_unavailable")
		} else {
			names := []string{"files_scanned", "lines_scanned", "records", "withheld", "scan_limited", "page", "has_more"}
			if !support.ValidateLogPage(page.Entries) || !support.ValidateResult(support.Tool{Metrics: names}, support.Result{Status: "ok", Metrics: page.Metrics}) {
				reply = failure("unavailable", "invalid_projection")
			} else {
				page.Role = r.Role
				page.NextCursor = ""
				if page.Metrics["has_more"] == 1 {
					e.mu.Lock()
					id := opaque()
					e.cursors[id] = cursor{owner: j.owner, kind: "logs", role: r.Role, offset: cur.offset + 1, expires: j.expires, host: logHost}
					e.expireAt(j.expires)
					e.mu.Unlock()
					page.NextCursor = id
				}
				reply.Logs = &page
				if page.Metrics["withheld"] > 0 || page.Metrics["scan_limited"] > 0 || page.Metrics["has_more"] > 0 {
					reply.Status = "warning"
					reply.Reason = "coverage_limited"
				}
			}
		}
	} else {
		if len(defs) > 0 {
			snapCtx, cancel := context.WithTimeout(ctx, time.Duration(e.options.Limits.SnapshotSeconds)*time.Second)
			defer cancel()
			current = e.snapshot(snapCtx, j, c, defs)
		}
		reply.Snapshot = current
		if current != nil {
			for _, o := range current.Checks {
				if o.Status != "ok" {
					reply.Status = "warning"
					reply.Reason = "coverage_limited"
					break
				}
			}
		}
		if baseline != nil && current != nil {
			if !compatible(baseline, current) {
				reply = failure("invalid_request", "incompatible_snapshots")
			} else {
				reply.Comparison = compare(baseline, current)
			}
		}
	}
	if ctx.Err() != nil {
		reply = failure("unavailable", "cancelled")
		reply.State = "cancelled"
		if j.session.ctx.Err() == context.DeadlineExceeded {
			reply.Reason = "session_deadline"
			reply.State = "timed_out"
		}
	}
	e.finish(j, reply)
}
func (e *Engine) finish(j *job, reply Reply) {
	if !e.allowed(j.owner) {
		e.Revoke(j.owner)
		return
	}
	if !e.audit("diagnostic_completed", map[string]any{"diagnostic_id": j.session.id, "job_id": j.reply.JobID, "status": reply.Status, "reason_code": reply.Reason}) {
		reply = failure("denied", "audit_unavailable")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if j.reply.State == "cancelled" {
		return
	}
	if _, ok := e.jobs[j.reply.JobID]; !ok {
		return
	}
	reply.DiagnosticID = j.session.id
	reply.JobID = j.reply.JobID
	reply.ExpiresAt = &j.expires
	if reply.State == "" {
		reply.State = "completed"
	}
	reply = bounded(reply)
	if reply.Snapshot != nil {
		e.snapshots[reply.Snapshot.ID] = savedSnapshot{j.owner, reply.Snapshot}
	}
	j.reply = reply
}
func (e *Engine) snapshot(ctx context.Context, j *job, c Catalog, defs []Definition) *Snapshot {
	start := e.now()
	s := &Snapshot{ID: opaque(), DiagnosticID: j.session.id, StartedAt: start, ExpiresAt: j.expires, Scope: c.Placement, CatalogRevision: c.Revision, Checks: make([]Observation, len(defs)), Findings: []Finding{}, Limitations: []string{"only_listed_checks_observed", "client_device_not_observed", "technical_health_does_not_validate_analysis"}}
	// Dependency levels remain ordered; independent checks within each level share
	// the same two slots as other jobs in this installation session.
	observed := map[string]Observation{}
	for left := 0; left < len(defs); {
		end := left + 1
		for end < len(defs) && len(defs[end].Dependencies) == 0 {
			end++
		}
		var wg sync.WaitGroup
		for i := left; i < end; i++ {
			i := i
			d := defs[i]
			blocked := []string{}
			for _, dep := range d.Dependencies {
				if previous, ok := observed[dep]; !ok || previous.Status != "ok" {
					blocked = append(blocked, dep)
				}
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				o := Observation{ID: d.ID, Version: d.Version, Target: d.Target, ObservedAt: e.now(), Status: "unavailable", Reason: "check_unavailable", CounterAccuracy: "exact"}
				if len(blocked) > 0 {
					o.Reason = "dependency_unavailable"
					o.BlockedBy = blocked
				} else if !d.Supported {
					o.Status = "unsupported"
					o.Reason = d.Reason
				} else if !d.Available {
					o.Reason = d.Reason
				} else {
					checkCtx, cancel := context.WithTimeout(ctx, time.Duration(min(d.TimeoutSeconds, 60))*time.Second)
					defer cancel()
					started := time.Now()
					select {
					case j.session.slots <- struct{}{}:
						defer func() { <-j.session.slots }()
					case <-ctx.Done():
						o.Reason = "deadline"
						if o.Metrics == nil {
							o.CounterAccuracy = "unknown"
						}
						s.Checks[i] = o
						return
					}
					if !e.allowed(j.owner) {
						o.Status = "permission_denied"
						o.Reason = "permission_denied"
					} else if !e.audit("diagnostic_check", map[string]any{"diagnostic_id": j.session.id, "check_id": d.ID, "target": d.Target}) {
						o.Status = "denied"
						o.Reason = "audit_unavailable"
					} else {
						o = safeCheck(j.session.host, checkCtx, d)
						o.ID = d.ID
						o.Version = d.Version
						o.Target = d.Target
						o.ObservedAt = e.now()
						o.DurationMS = time.Since(started).Milliseconds()
						if checkCtx.Err() != nil {
							o.Status = "unavailable"
							o.Reason = "deadline"
							o.Metrics = nil
						}
						cancel()
						names := []string{}
						for name := range d.Metrics {
							names = append(names, name)
						}
						if !support.ValidateResult(support.Tool{Metrics: names}, support.Result{Status: o.Status, Metrics: o.Metrics}) {
							o.Status = "unavailable"
							o.Reason = "invalid_projection"
							o.Metrics = nil
						}
						if o.Status == "ok" && len(o.Metrics) == 0 {
							o.Status = "unavailable"
							o.Reason = "no_observations"
						}
						if !knownReason(o.Reason) {
							o.Status = "unavailable"
							o.Reason = "invalid_projection"
							o.Metrics = nil
						}
						o.BlockedBy = nil
						if o.Withheld != nil && (*o.Withheld < 0 || *o.Withheld > 1<<53) {
							o.Withheld = nil
						}
						if !e.audit("diagnostic_check_completed", map[string]any{"diagnostic_id": j.session.id, "check_id": d.ID, "status": o.Status, "duration_ms": o.DurationMS}) {
							o.Status = "denied"
							o.Reason = "audit_unavailable"
							o.Metrics = nil
						}
						if o.CounterAccuracy != "lower_bound" && o.CounterAccuracy != "exact" {
							o.CounterAccuracy = "exact"
						}
					}
				}
				s.Checks[i] = o
			}()
		}
		wg.Wait()
		for i := left; i < end; i++ {
			observed[s.Checks[i].ID] = s.Checks[i]
		}
		left = end
	}
	s.FinishedAt = e.now()
	if c.Truncated {
		s.Limitations = append(s.Limitations, "catalog_truncated")
	}
	for _, o := range s.Checks {
		if o.Status != "ok" {
			s.Limitations = append(s.Limitations, o.ID+":"+o.Reason)
		}
		s.Findings = append(s.Findings, findings(o)...)
	}
	return s
}
func compatible(a, b *Snapshot) bool {
	if a.Scope != b.Scope || a.CatalogRevision != b.CatalogRevision || len(a.Checks) != len(b.Checks) || b.StartedAt.Before(a.StartedAt) {
		return false
	}
	for i, x := range a.Checks {
		y := b.Checks[i]
		if x.ID != y.ID || x.Version != y.Version || x.Target != y.Target {
			return false
		}
	}
	return true
}
func compare(a, b *Snapshot) *Comparison {
	c := &Comparison{BaselineID: a.ID, CurrentID: b.ID, IntervalMS: b.StartedAt.Sub(a.StartedAt).Milliseconds(), Deltas: []Delta{}, Interpretation: "counter_changes_do_not_prove_recovery"}
	for i, x := range a.Checks {
		y := b.Checks[i]
		if x.Status != "ok" || y.Status != "ok" {
			continue
		}
		for k, v := range x.Metrics {
			if n, ok := y.Metrics[k]; ok {
				c.Deltas = append(c.Deltas, Delta{x.ID, k, n - v, "signed_counter_delta"})
			}
		}
	}
	sort.Slice(c.Deltas, func(i, j int) bool {
		if c.Deltas[i].CheckID == c.Deltas[j].CheckID {
			return c.Deltas[i].Metric < c.Deltas[j].Metric
		}
		return c.Deltas[i].CheckID < c.Deltas[j].CheckID
	})
	return c
}
func findings(o Observation) []Finding {
	rules := []struct{ metric, rule, recommendation string }{{"paused", "processing_paused", "review_processing_pause"}, {"expired_leases", "expired_processing_lease", "inspect_worker_and_llm"}, {"expired_llm", "expired_llm_lease", "inspect_worker_and_llm"}, {"topics_exhausted", "analysis_attempts_exhausted", "review_analysis_failure"}, {"auth_required", "source_auth_required", "review_connection_login"}, {"source_error", "source_sync_error", "check_source_connection"}, {"runtime_error", "plugin_runtime_error", "inspect_plugin_logs"}, {"failed", "component_failures", "inspect_component_failure"}, {"missing_required", "source_configuration_incomplete", "review_connection_configuration"}}
	result := []Finding{}
	for _, r := range rules {
		if o.Metrics[r.metric] > 0 {
			result = append(result, Finding{RuleID: r.rule, Severity: "warning", Evidence: []string{checkKey(o.ID, o.Target) + "." + r.metric}, Recommendation: r.recommendation})
		}
	}
	if o.Status == "failed" {
		result = append(result, Finding{RuleID: "check_condition_failed", Severity: "error", Evidence: []string{checkKey(o.ID, o.Target)}, Recommendation: "inspect_failed_check"})
	}
	return result
}

func safeCheck(host Host, ctx context.Context, d Definition) Observation {
	if ctx.Err() != nil {
		return Observation{Status: "unavailable", Reason: "deadline"}
	}
	result := make(chan Observation, 1)
	go func() {
		defer func() {
			if recover() != nil {
				result <- Observation{Status: "unavailable", Reason: "check_unavailable"}
			}
		}()
		result <- host.Check(ctx, d)
	}()
	select {
	case o := <-result:
		return o
	case <-ctx.Done():
		return Observation{Status: "unavailable", Reason: "deadline"}
	}
}
func knownReason(reason string) bool {
	switch reason {
	case "observed", "condition_not_met", "check_unavailable", "platform_adapter_unavailable", "endpoint_not_configured", "schema_unsupported", "database_unavailable", "provider_busy", "catalog_revision_changed", "cleanup_failed", "deadline", "plugin_handler_unavailable", "no_observations":
		return true
	}
	return false
}

func (s *session) close() {
	s.cancel()
	if s.release != nil {
		s.release()
	}
}
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	for _, s := range e.sessions {
		s.close()
	}
	e.active = nil
	e.sessions = map[string]*session{}
	e.jobs = map[string]*job{}
	e.snapshots = map[string]savedSnapshot{}
	e.cursors = map[string]cursor{}
	if closer, ok := e.options.Audit.(io.Closer); ok {
		_ = closer.Close()
	}
}

// Cache revocation is checked after completed jobs too. API and worker can
// invalidate a shared grant without waiting for the next model/tool request.
func (e *Engine) watchSession(s *session) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for range ticker.C {
		e.mu.Lock()
		exists := !e.closed && e.sessions[s.owner] == s
		if exists && !e.now().Before(s.retain) {
			e.cleanup()
			exists = false
		}
		e.mu.Unlock()
		if !exists {
			return
		}
		if !e.allowed(s.owner) {
			e.Revoke(s.owner)
			return
		}
	}
}
func (e *Engine) expireAt(at time.Time) {
	delay := at.Sub(e.now())
	if delay < 0 {
		delay = 0
	}
	time.AfterFunc(delay, func() { e.mu.Lock(); defer e.mu.Unlock(); e.cleanup() })
}
