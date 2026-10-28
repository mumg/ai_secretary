-- Chat admission is shared by API and worker processes. Expired waiting
-- leases are ignored so a stopped process cannot keep background work blocked.
ALTER TABLE llm_recent_requests ADD COLUMN priority INTEGER NOT NULL DEFAULT 0;
CREATE INDEX ix_llm_recent_waiting_priority ON llm_recent_requests(priority,lease_until)
 WHERE outcome='pending' AND phase='waiting';
