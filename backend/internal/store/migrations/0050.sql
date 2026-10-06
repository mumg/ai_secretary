CREATE TABLE plugin_context_entries (
    plugin_id VARCHAR(128) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    key VARCHAR(64) NOT NULL,
    value_cipher TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (plugin_id, key)
);
