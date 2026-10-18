-- Pending requests have a bounded liveness lease, renewed by their process.
ALTER TABLE llm_recent_requests ADD COLUMN lease_until TIMESTAMPTZ;
-- Pre-upgrade requests have no live owner in the new runtime. Allow a short
-- transition window rather than presenting them as running for an hour.
UPDATE llm_recent_requests SET lease_until=now()+interval '45 seconds' WHERE outcome='pending';
