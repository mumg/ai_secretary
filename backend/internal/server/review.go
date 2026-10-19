package server

import (
	"encoding/json"
	"net/mail"
	"strings"
)

func validateReview(b M) {
	textField(b, "category", 1, 16, true)
	enum(b, "category", "mail", "task", "other")
	textField(b, "title", 1, 500, true)
	textField(b, "description", 0, 20000, false)
	if clean(str(b, "title")) == "" || len(must(json.Marshal(b["payload"]))) > 256<<10 {
		fail(422, "Invalid review content")
	}
	if b["payload"] != nil && len(obj(b, "payload")) == 0 {
		fail(422, "Expected non-empty review payload")
	}
	if b["category"] == "mail" {
		p := obj(b, "payload")
		textField(p, "subject", 1, 500, true)
		textField(p, "body", 1, 200000, true)
		recipients, ok := p["recipients"].([]any)
		if !ok || len(recipients) == 0 || len(recipients) > 200 {
			fail(422, "Mail recipients required")
		}
		for _, value := range recipients {
			address, ok := value.(string)
			parsed, err := mail.ParseAddress(address)
			if !ok || err != nil || parsed.Address != address || !strings.Contains(address, "@") {
				fail(422, "Invalid mail recipient")
			}
		}
	}
}

func (q *request) createReview(b M, runID any, step any) M {
	validateReview(b)
	id := newID()
	q.exec(`INSERT INTO review_items(id,category,title,description,payload,run_id,step) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, b["category"], b["title"], str(b, "description"), must(json.Marshal(obj(b, "payload"))), runID, step)
	return q.one("SELECT * FROM review_items WHERE id=$1", id)
}

func (s *Server) reviewRoutes() {
	s.route("GET /api/v1/review", false, func(q *request) any {
		offset, limit, _ := q.pagination()
		query := clean(q.r.URL.Query().Get("q"))
		if len([]rune(query)) > 200 {
			fail(422, "Query too long")
		}
		rows := q.rows(`SELECT * FROM (
   SELECT id,'review' AS kind,category,title,description,created_at,false AS is_simulation,NULL::uuid AS workflow_run_id FROM review_items WHERE status='PENDING' AND (run_id IS NULL OR EXISTS (SELECT 1 FROM workflow_runs r WHERE r.id=run_id AND r.state='WAITING_REVIEW'))
   UNION ALL SELECT w.id,'review',CASE WHEN r.object_type IN ('task','assignment') THEN 'task' ELSE 'other' END,w.title,w.description,w.created_at,r.mode='simulation',w.run_id FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE w.state='PENDING' AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED')
   UNION ALL SELECT id,'task','task',title,description,created_at,false,NULL::uuid FROM tasks WHERE status='NEEDS_CONFIRMATION' AND NOT EXISTS(SELECT 1 FROM wf_runs r JOIN wf_reviews w ON w.run_id=r.id WHERE r.mode='live' AND r.object_type='task' AND r.object_id=tasks.id::text AND w.state='PENDING')
   UNION ALL SELECT id,'delegation','task',title,description,created_at,false,NULL::uuid FROM delegations WHERE status='IN_REVIEW' AND NOT EXISTS(SELECT 1 FROM wf_runs r JOIN wf_reviews w ON w.run_id=r.id WHERE r.mode='live' AND r.object_type='assignment' AND r.object_id=delegations.id::text AND w.state='PENDING')
  ) items WHERE ($1='' OR strpos(lower(title||' '||coalesce(description,'')),lower($1))>0)
  ORDER BY CASE category WHEN 'mail' THEN 0 WHEN 'task' THEN 1 ELSE 2 END,created_at,id LIMIT $2 OFFSET $3`, query, limit+1, offset)
		more := len(rows) > limit
		if more {
			rows = rows[:limit]
		}
		return M{"items": rows, "has_more": more}
	})
	s.route("POST /api/v1/review", true, func(q *request) any {
		item := q.createReview(q.body(), nil, nil)
		q.status = 201
		return item
	})
	s.route("GET /api/v1/review/{id}", false, func(q *request) any {
		if item := q.workflowReview(q.id("id")); item != nil {
			return item
		}
		return q.one("SELECT * FROM review_items WHERE id=$1", q.id("id"))
	})
	s.route("POST /api/v1/review/{id}/decision", true, func(q *request) any {
		id := q.id("id")
		b := q.body()
		if q.workflowReview(id) != nil {
			return q.workflowReviewDecision(id, b)
		}
		textField(b, "status", 1, 16, true)
		enum(b, "status", "APPROVED", "REJECTED")
		// Always lock the run before its review, matching the workflow producer.
		item := q.one("SELECT * FROM review_items WHERE id=$1", id)
		runState := ""
		if item["run_id"] != nil {
			run := q.one(`SELECT r.* FROM workflow_runs r JOIN plugin_installations p ON p.id=r.workflow_plugin_id
    JOIN plugin_installations source ON source.id=r.source_plugin_id
    JOIN communication_sources cs ON cs.id=source.source_id
    WHERE r.id=$1 AND p.enabled AND source.enabled AND cs.enabled AND r.workflow_digest=p.package_sha256 FOR UPDATE OF r`, item["run_id"])
			runState = str(run, "state")
		}
		item = q.one("SELECT * FROM review_items WHERE id=$1 FOR UPDATE", id)
		if item["status"] != "PENDING" {
			if item["status"] == b["status"] {
				return item
			}
			fail(409, "Review already decided")
		}
		if item["run_id"] != nil && runState != "WAITING_REVIEW" {
			fail(409, "Workflow no longer awaits this review")
		}
		q.exec("UPDATE review_items SET status=$2,decided_at=now() WHERE id=$1", id, b["status"])
		if item["run_id"] != nil {
			if b["status"] == "APPROVED" {
				q.exec("UPDATE workflow_runs SET state='PENDING',attempts=0,next_at=now(),updated_at=now() WHERE id=$1", item["run_id"])
			} else {
				q.exec("UPDATE workflow_runs SET state='FAILED',error='Review rejected',updated_at=now() WHERE id=$1", item["run_id"])
			}
		}
		return q.one("SELECT * FROM review_items WHERE id=$1", id)
	})
	s.route("POST /api/v1/plugins/{plugin}/workflow:review", true, func(q *request) any {
		p, b := q.workflowBody(pluginWorkflowExecute)
		run := q.workflowOwned(p, b)
		textField(b, "step", 1, 80, true)
		validateReview(b)
		existing := q.rows("SELECT * FROM review_items WHERE run_id=$1 AND step=$2", run["id"], b["step"])
		if len(existing) > 0 {
			item := existing[0]
			if item["title"] != b["title"] || item["category"] != b["category"] || str(item, "description") != str(b, "description") || hash(item["payload"]) != hash(obj(b, "payload")) {
				fail(409, "Reviewed content changed")
			}
			return item
		}
		item := q.createReview(b, run["id"], b["step"])
		q.exec("UPDATE workflow_runs SET state='WAITING_REVIEW',lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1", run["id"])
		return item
	})
}
