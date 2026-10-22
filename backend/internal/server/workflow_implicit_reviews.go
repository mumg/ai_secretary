package server

// This historic template is used only to identify unmodified implicit reviews.
// User-authored confirmation processes retain their own behavior and decisions.
func workflowLegacyTaskConfirmation(kind string) workflowGraph {
	g := workflowLinear([]string{"core.trigger", "core.condition", "core.review", "core." + kind + ".confirm", "core.plan", "core.finish", "core." + kind + ".reject"})
	g.Nodes[0].Parameters = M{"object_type": kind}
	status := "NEEDS_CONFIRMATION"
	if kind == "assignment" {
		status = "IN_REVIEW"
	}
	g.Nodes[1].Parameters = M{"path": "original.status", "operator": "equals", "value": status}
	g.Nodes[2].Parameters = M{"title": "Подтвердите объект", "domain_confirmation": true}
	g.Connections["step-1"] = map[string][][]workflowConnection{"main": {{{Node: "step-2", Type: "main"}}, {{Node: "step-4", Type: "main"}}}}
	g.Connections["step-2"] = map[string][][]workflowConnection{"main": {{{Node: "step-3", Type: "main"}}, {{Node: "step-6", Type: "main"}}}}
	delete(g.Connections, "step-5")
	g.Connections["step-6"] = map[string][][]workflowConnection{"main": {{{Node: "step-5", Type: "main"}}}}
	return g
}

func (q *request) workflowRetireImplicitReviews() {
	tag, err := q.db.Exec(q.Context, q.wfSQL(`INSERT INTO wf_sessions(id,view) VALUES('retire-implicit-task-reviews-v1','{}') ON CONFLICT DO NOTHING`))
	check(err)
	if tag.RowsAffected() == 0 {
		return
	}
	for _, run := range q.wfRows(`SELECT * FROM wf_runs WHERE definition_id IN ('builtin.tasks','builtin.assignments') AND mode='live' AND state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED') ORDER BY id FOR UPDATE`) {
		kind := str(run, "object_type")
		if kind != "task" && kind != "assignment" {
			continue
		}
		if !workflowUpdateGraphMatches(workflowDecode(run["graph"]), workflowLegacyTaskConfirmation(kind), str(run, "definition_id")) {
			continue
		}
		if len(q.wfRows(`SELECT id FROM wf_reviews WHERE run_id=$1 AND state IN ('APPROVED','REJECTED')`, run["id"])) > 0 {
			continue
		}
		q.workflowCancel(run, false)
	}
}
