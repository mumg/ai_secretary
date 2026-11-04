package server

func (q *request) newObjectCounts() M {
	return q.one(`SELECT
 (SELECT count(*) FROM chat_requests WHERE session_id IS NOT NULL AND ` + unreadChatResult + `) AS chat,
 (SELECT count(*) FROM tasks WHERE viewed_at IS NULL AND status NOT IN ('COMPLETED','CANCELLED')) AS tasks,
 (SELECT count(*) FROM delegations WHERE viewed_at IS NULL AND status NOT IN ('COMPLETED','CANCELLED')) AS delegations,
 (SELECT count(*) FROM review_items i WHERE i.status='PENDING' AND NOT EXISTS(SELECT 1 FROM review_seen v WHERE v.review_id=i.id) AND (i.run_id IS NULL OR EXISTS(SELECT 1 FROM workflow_runs r WHERE r.id=i.run_id AND r.state='WAITING_REVIEW')))
 +(SELECT count(*) FROM wf_reviews w JOIN wf_runs r ON r.id=w.run_id WHERE w.state='PENDING' AND r.state NOT IN ('CANCELLED','REJECTED','COMPLETED') AND (r.object_type IS DISTINCT FROM 'chat' OR r.mode='simulation') AND NOT EXISTS(SELECT 1 FROM review_seen v WHERE v.review_id=w.id)) AS review`)
}
func (s *Server) newObjectCountRoutes() {
	s.route("GET /api/v1/ui/new-counts", false, func(q *request) any { return q.newObjectCounts() })
	s.route("PUT /api/v1/review/{id}/viewed", true, func(q *request) any {
		id := q.id("id")
		if len(q.rows(`SELECT id FROM review_items WHERE id=$1 UNION ALL SELECT id FROM wf_reviews WHERE id=$1`, id)) == 0 {
			fail(404, "Review not found")
		}
		q.exec(`INSERT INTO review_seen(review_id) VALUES($1) ON CONFLICT DO NOTHING`, id)
		return q.newObjectCounts()
	})
}
