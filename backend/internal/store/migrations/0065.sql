-- Recheck events that were queued before exclusions moved to ingestion time.
INSERT INTO analysis_filter_jobs (cursor_id)
SELECT NULL WHERE EXISTS (SELECT 1 FROM communication_events LIMIT 1);
