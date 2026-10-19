-- Missing counters stay NULL: historical byte counts are not token usage.
ALTER TABLE llm_recent_requests
 ADD COLUMN provider TEXT NOT NULL DEFAULT '',
 ADD COLUMN input_tokens BIGINT,
 ADD COLUMN output_tokens BIGINT,
 ADD COLUMN input_tokens_estimated BOOLEAN NOT NULL DEFAULT false,
 ADD COLUMN output_tokens_estimated BOOLEAN NOT NULL DEFAULT false,
 ADD CONSTRAINT llm_recent_input_tokens_nonnegative CHECK(input_tokens >= 0),
 ADD CONSTRAINT llm_recent_output_tokens_nonnegative CHECK(output_tokens >= 0);
CREATE INDEX llm_recent_requests_finished_at_idx ON llm_recent_requests(finished_at)
 WHERE finished_at IS NOT NULL;
