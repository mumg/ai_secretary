package server

// A weighted mean measures decoding, not queue/prompt latency or idle time.
// Pending requests contribute their latest immutable stream snapshot; an idle
// status refresh never extends generation_ms after the last received token.
func (q *request) llmGenerationSpeeds() map[string]M {
	rows := q.rows(`SELECT connection_id,provider,model,
 sum(output_tokens)::double precision*1000/sum(generation_ms) AS avg_tokens_per_second,
 bool_or(output_tokens_estimated OR generation_ms_estimated) AS avg_tokens_per_second_estimated
 FROM llm_recent_requests
 WHERE generation_ms>0 AND output_tokens>0 AND (
  (outcome<>'pending' AND finished_at>=now()-interval '24 hours') OR
  (outcome='pending' AND phase='running' AND lease_until>clock_timestamp()))
 GROUP BY connection_id,provider,model`)
	values := map[string]M{}
	for _, row := range rows {
		values[llmGenerationKey(row)] = row
	}
	return values
}

func llmGenerationKey(row M) string {
	return str(row, "connection_id") + "\x00" + str(row, "provider") + "\x00" + str(row, "model")
}
