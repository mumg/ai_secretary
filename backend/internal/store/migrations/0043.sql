CREATE TABLE plugin_installations (
    id VARCHAR(128) PRIMARY KEY,
    source_id VARCHAR(128) NOT NULL UNIQUE REFERENCES communication_sources(id) ON DELETE CASCADE,
    secret_encrypted TEXT NOT NULL,
    permissions JSONB NOT NULL DEFAULT '[]'::jsonb,
    package_version VARCHAR(64),
    package_sha256 VARCHAR(64),
    package_manifest JSONB,
    package_bytes BYTEA,
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE plugin_request_nonces (
    plugin_id VARCHAR(128) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    nonce VARCHAR(128) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (plugin_id, nonce)
);
CREATE INDEX ix_plugin_request_nonces_expiry ON plugin_request_nonces(expires_at);
