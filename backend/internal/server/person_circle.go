package server

import "sort"

// Only source identities with an authoritative email or a unique source/login
// mapping establish interaction evidence. A name match must never reinforce itself.
func (q *request) observePersonCommunications(event M) {
	id := str(event, "id")
	if !validUUID(id) {
		return
	}
	q.exec(`DELETE FROM person_communications WHERE event_id=$1`, id)
	if event["event_type"] != "email" && event["event_type"] != "message" {
		return
	}
	people := append(roster(event), authorPeople(str(event, "author"))...)
	seen := map[string]bool{}
	own := q.ownMeetingAddresses()
	if len(people) > 10 {
		return
	}
	for _, p := range people {
		_, login, email, external := directoryIdentity(p)
		var candidates []M
		if email != "" {
			candidates = q.directoryCandidates("email", email, "")
		} else if external != "" {
			candidates = q.directoryCandidates("external_id", external, str(event, "source_id"))
		} else if login != "" {
			candidates = q.directoryCandidates("login", login, "")
		}
		if len(candidates) != 1 {
			continue
		}
		if own[str(candidates[0], "primary_email")] {
			continue
		}
		personID := str(candidates[0], "id")
		if seen[personID] {
			continue
		}
		seen[personID] = true
		q.exec(`INSERT INTO person_communications(person_id,event_id,occurred_at,direction) VALUES($1,$2,coalesce($3::timestamptz,now()),$4) ON CONFLICT DO NOTHING`, personID, id, event["occurred_at"], str(event, "direction"))
	}
}

// Counting distinct days (rather than messages) avoids favoring automated bursts.
const personCircleScoreSQL = `SELECT d.id,d.display_name,d.primary_email,d.close_circle_pinned,
 count(DISTINCT c.occurred_at::date) FILTER(WHERE c.occurred_at>now()-interval '90 days') AS active_days,
 count(DISTINCT c.occurred_at::date) FILTER(WHERE c.occurred_at>now()-interval '30 days') AS recent_days,
 max(c.occurred_at) AS last_contact_at
 FROM person_directory d LEFT JOIN person_communications c ON c.person_id=d.id AND c.occurred_at>now()-interval '180 days' AND c.occurred_at<=now()`

func circleScore(row M) float64 {
	if boolean(row, "close_circle_pinned") {
		return 10000
	}
	if num(row, "active_days") < 3 || num(row, "recent_days") == 0 {
		return 0
	}
	return num(row, "active_days") + 2*num(row, "recent_days")
}
func (q *request) rankCircle(rows []M) []M {
	if len(rows) == 0 {
		return rows
	}
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, str(r, "id"))
	}
	scores := map[string]M{}
	for _, r := range q.rows(personCircleScoreSQL+` WHERE d.id=ANY($1::uuid[]) GROUP BY d.id`, ids) {
		scores[str(r, "id")] = r
	}
	for _, r := range rows {
		score := scores[str(r, "id")]
		r["close_circle_score"] = circleScore(score)
		r["close_circle"] = circleScore(score) > 0
		r["close_circle_pinned"] = boolean(score, "close_circle_pinned")
		r["last_contact_at"] = score["last_contact_at"]
	}
	sort.SliceStable(rows, func(i, j int) bool { return num(rows[i], "close_circle_score") > num(rows[j], "close_circle_score") })
	return rows
}
func circlePreferred(rows []M) bool {
	if len(rows) == 0 || num(rows[0], "close_circle_score") == 0 {
		return false
	}
	return len(rows) == 1 || num(rows[1], "close_circle_score") == 0 || num(rows[0], "close_circle_score") >= 2*num(rows[1], "close_circle_score")
}
func (s *Server) personCircleRoutes() {
	s.route("GET /api/v1/persons/close-circle", false, func(q *request) any {
		rows := q.rows(personCircleScoreSQL + ` GROUP BY d.id HAVING d.close_circle_pinned OR count(DISTINCT c.occurred_at::date) FILTER(WHERE c.occurred_at>now()-interval '90 days')>=3 ORDER BY d.close_circle_pinned DESC,count(DISTINCT c.occurred_at::date) DESC,d.id LIMIT 100`)
		out := []M{}
		for _, r := range q.rankCircle(rows) {
			if boolean(r, "close_circle") {
				out = append(out, r)
			}
		}
		return M{"items": out}
	})
	s.route("PUT /api/v1/persons/{id}/close-circle", true, func(q *request) any {
		b := q.body()
		pinned, ok := b["pinned"].(bool)
		if !ok {
			fail(422, "pinned must be boolean")
		}
		id := q.id("id")
		q.exec(`UPDATE person_directory SET close_circle_pinned=$2,updated_at=now() WHERE id=$1`, id, pinned)
		return q.one(`SELECT * FROM person_directory WHERE id=$1`, id)
	})
}
