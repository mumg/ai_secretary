package server

// History classification is part of event ingestion, not generic insertion.
func (q *request) createEvent(values M) M {
	row := q.insert("communication_events", values)
	q.exec("UPDATE communication_events SET notification_history=EXISTS (SELECT 1 FROM communication_sources WHERE id=$3 AND $2::timestamptz<=created_at) WHERE id=$1", row["id"], row["occurred_at"], row["source_id"])
	return row
}
