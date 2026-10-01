ALTER TABLE tasks ADD COLUMN viewed_at TIMESTAMPTZ;
ALTER TABLE delegations ADD COLUMN viewed_at TIMESTAMPTZ;

-- Existing records predate the "new" indicator and must not all appear unread.
UPDATE tasks SET viewed_at = created_at;
UPDATE delegations SET viewed_at = created_at;
