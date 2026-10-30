-- Output files belong to the user, not to a disposable plugin process.
CREATE TABLE plugin_file_settings (
 plugin_id TEXT PRIMARY KEY REFERENCES plugin_installations(id) ON DELETE CASCADE,
 project_ids JSONB NOT NULL DEFAULT '[]',
 default_project_id UUID REFERENCES tags(id) ON DELETE SET NULL
);
CREATE TABLE plugin_files (
 id UUID PRIMARY KEY,
 plugin_id TEXT REFERENCES plugin_installations(id) ON DELETE SET NULL,
 operation_id UUID UNIQUE REFERENCES wf_steps(id) ON DELETE SET NULL,
 project_id UUID REFERENCES tags(id) ON DELETE SET NULL,
 storage_kind TEXT NOT NULL CHECK(storage_kind IN ('temporary','project')),
 filename TEXT NOT NULL, media_type TEXT NOT NULL, size_bytes BIGINT NOT NULL,
 sha256 TEXT NOT NULL, storage_key TEXT NOT NULL UNIQUE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), deleted_at TIMESTAMPTZ
);
CREATE INDEX plugin_files_owner ON plugin_files(plugin_id,created_at DESC);
