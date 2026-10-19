ALTER TABLE wf_definitions ADD COLUMN owner_plugin_id TEXT;
ALTER TABLE wf_definitions ADD COLUMN fallback BOOLEAN NOT NULL DEFAULT false;
