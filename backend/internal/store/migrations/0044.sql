ALTER TABLE plugin_installations
    ADD COLUMN runtime_state TEXT NOT NULL DEFAULT 'STOPPED',
    ADD COLUMN runtime_error TEXT NOT NULL DEFAULT '',
    ADD COLUMN runtime_updated_at TIMESTAMPTZ;

-- Packages installed before this release were never executed. Require an
-- explicit activation before launching them for the first time.
UPDATE plugin_installations SET enabled=false, updated_at=now()
WHERE package_bytes IS NOT NULL;
