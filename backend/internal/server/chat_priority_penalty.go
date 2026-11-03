package server

const chatPriorityPenaltySeconds = 30

func (q *request) renewChatPriority(call AnalysisRequest, cfg M) error {
	if q.llmQueuePriority(call) < 100 {
		return nil
	}
	_, err := q.server.Pool.Exec(q.Context, `INSERT INTO llm_chat_priority(connection_id,blocked_until)
 VALUES($1,clock_timestamp()+$2::int*interval '1 second') ON CONFLICT(connection_id)
 DO UPDATE SET blocked_until=greatest(llm_chat_priority.blocked_until,excluded.blocked_until)`, telemetryConnectionID(cfg), chatPriorityPenaltySeconds)
	return err
}
