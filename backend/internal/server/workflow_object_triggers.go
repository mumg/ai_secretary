package server

import (
	"context"
	"fmt"
)

// A legacy multi-kind input becomes typed start nodes sharing the same next
// stage. Published versions and running snapshots are never rewritten.
func workflowUpgradeObjectTriggers(g workflowGraph, definition string) (workflowGraph, bool) {
	changed := false
	count := len(g.Nodes)
	for i := 0; i < count; i++ {
		n := g.Nodes[i]
		if n.Type != "core.trigger" || str(n.Parameters, "object_type") != "" {
			continue
		}
		types := workflowTriggerTypes(n)
		manual := false
		if len(types) == 0 {
			types = []string{"message"}
			manual = true
			if definition == "builtin.optional_mr" || len(definition) > 7 && definition[:7] == "plugin." {
				types = []string{"merge_request"}
				manual = definition != "builtin.optional_mr"
			}
		}
		for j, kind := range types {
			next := n
			next.Parameters = workflowClone(n.Parameters)
			next.Component = nil
			next.Parameters["object_type"] = kind
			for _, key := range []string{"event_types", "priority", "subscriber"} {
				delete(next.Parameters, key)
			}
			if manual {
				next.Settings = workflowClone(n.Settings)
				if next.Settings == nil {
					next.Settings = M{}
				}
				next.Settings["manual_only"] = true
			}
			if j == 0 {
				g.Nodes[i] = next
			} else {
				next.ID = fmt.Sprintf("input-%s-%d", kind, len(g.Nodes))
				for {
					if _, ok := g.node(next.ID); !ok {
						break
					}
					next.ID += "x"
				}
				next.Position = []float64{n.Position[0], n.Position[1] + float64(j*140)}
				g.Nodes = append(g.Nodes, next)
				g.Connections[next.ID] = g.Connections[n.ID]
			}
		}
		changed = true
	}
	if definition == "builtin.optional_mr" {
		hasTask := false
		for _, n := range g.Nodes {
			hasTask = hasTask || n.Type == "core.create_task"
		}
		if !hasTask && len(g.Nodes) == 3 && g.Nodes[1].Type == "core.optional" && g.Nodes[2].Type == "core.finish" {
			template := workflowMRDefault()
			js, task := template.Nodes[2], template.Nodes[3]
			js.ID = "mr-prepare-task"
			task.ID = "mr-create-task"
			finish := g.Nodes[2].ID
			g.Connections[g.Nodes[1].ID] = map[string][][]workflowConnection{"main": {{{Node: js.ID, Type: "main"}}}}
			g.Connections[js.ID] = map[string][][]workflowConnection{"main": {{{Node: task.ID, Type: "main"}}}}
			g.Connections[task.ID] = map[string][][]workflowConnection{"main": {{{Node: finish, Type: "main"}}}}
			g.Nodes = append(g.Nodes, js, task)
			changed = true
		}
	}
	return g, changed
}
func (q *request) workflowMigrateObjectTriggers() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('migration-object-triggers-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,builtin) VALUES('builtin.optional_mr','Обработка MR','Обработка объекта MR с опциональным вызовом и созданием задачи',$1,1,true) ON CONFLICT DO NOTHING`, workflowJSON(workflowMRDefault()))
	q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id='builtin.optional_mr' ON CONFLICT DO NOTHING`)
	for _, d := range q.wfRows(`SELECT * FROM wf_definitions`) {
		if g, changed := workflowUpgradeObjectTriggers(workflowDecode(d["draft"]), str(d, "id")); changed {
			q.wfExec(`UPDATE wf_definitions SET draft=$2,draft_revision=draft_revision+1,updated_at=now() WHERE id=$1`, d["id"], workflowJSON(g))
		}
		if num(d, "published_version") > 0 {
			v := q.wfOne(`SELECT graph FROM wf_versions WHERE definition_id=$1 AND version=$2`, d["id"], d["published_version"])
			if g, changed := workflowUpgradeObjectTriggers(workflowDecode(v["graph"]), str(d, "id")); changed {
				next := int(num(q.wfOne(`SELECT max(version) AS version FROM wf_versions WHERE definition_id=$1`, d["id"]), "version")) + 1
				q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) VALUES($1,$2,$3)`, d["id"], next, workflowJSON(g))
				q.wfExec(`UPDATE wf_definitions SET published_version=$2,updated_at=now() WHERE id=$1`, d["id"], next)
			}
		}
	}
}

// One source status summarizes sibling processes without making any sibling
// dependent on another's steps, review decisions or failure.
func (q *request) workflowEventGroupState(run M) {
	if run["mode"] != "live" || run["object_type"] != "event" {
		return
	}
	q.one(`SELECT id FROM communication_events WHERE id=$1 FOR NO KEY UPDATE`, run["object_id"])
	counts := q.wfOne(`SELECT count(*) FILTER(WHERE state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')) AS active,count(*) FILTER(WHERE state='FAILED') AS failed FROM wf_runs WHERE object_type='event' AND object_id=$1 AND event_key=$2 AND mode='live'`, run["object_id"], run["event_key"])
	state := "COMPLETED"
	detail := ""
	if num(counts, "active") > 0 {
		state = "PROCESSING"
	} else if num(counts, "failed") > 0 {
		state = "FAILED"
	}
	steps := q.wfOne(`SELECT count(*) FILTER(WHERE s.state='RETRY') AS retry,count(*) FILTER(WHERE s.state IN ('PENDING','RUNNING') OR s.state LIKE 'WAITING_%') AS busy,min(s.next_at) FILTER(WHERE s.state='RETRY') AS next_at,coalesce(max(s.attempts) FILTER(WHERE s.state IN ('RETRY','FAILED')),0) AS attempts FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE r.object_type='event' AND r.object_id=$1 AND r.event_key=$2 AND r.mode='live'`, run["object_id"], run["event_key"])
	if num(steps, "retry") > 0 && num(steps, "busy") == 0 {
		state = "PENDING"
	}
	if num(counts, "failed") > 0 || num(steps, "retry") > 0 {
		detail = str(q.wfOne(`SELECT s.error FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id WHERE r.object_type='event' AND r.object_id=$1 AND r.event_key=$2 AND s.state IN ('RETRY','FAILED') AND s.error<>'' ORDER BY s.updated_at DESC LIMIT 1`, run["object_id"], run["event_key"]), "error")
	}
	q.exec(`UPDATE communication_events SET analysis_state=CASE WHEN $2::text='COMPLETED' AND analysis_state IN ('IGNORED','SKIPPED') THEN analysis_state ELSE $2::text END,analysis_error=nullif($3,''),next_analysis_at=CASE WHEN $2::text='PENDING' THEN $5::timestamptz ELSE NULL END,analysis_attempts=greatest(analysis_attempts,$6::integer),analyzed_at=CASE WHEN $2::text='COMPLETED' THEN now() ELSE analyzed_at END,updated_at=now() WHERE id=$1 AND wf_run_id IN(SELECT id FROM wf_runs WHERE event_key=$4 AND mode='live')`, run["object_id"], state, detail, run["event_key"], steps["next_at"], int(num(steps, "attempts")))
}

// Reconcile source status in its own transaction, after domain locks have been
// released. A sibling that creates tasks must never invert event/task lock order.
func (s *Server) refreshWorkflowEventState(ctx context.Context, run M) {
	if run == nil || run["mode"] != "live" || run["object_type"] != "event" {
		return
	}
	s.job(ctx, func(q *request) bool { q.workflowEventGroupState(run); return true })
}
func (s *Server) refreshWorkflowEventStates(ctx context.Context) bool {
	worked, err := s.job(ctx, func(q *request) bool {
		runs := q.wfRows(`SELECT r.* FROM communication_events e JOIN wf_runs r ON r.id=e.wf_run_id WHERE r.mode='live' AND r.object_type='event' AND EXISTS(SELECT 1 FROM wf_runs x WHERE x.object_type='event' AND x.object_id=r.object_id AND x.event_key=r.event_key AND x.mode='live' AND x.updated_at>e.updated_at) ORDER BY e.id LIMIT 20`)
		for _, run := range runs {
			q.workflowEventGroupState(run)
		}
		return len(runs) > 0
	})
	return err == nil && worked
}
