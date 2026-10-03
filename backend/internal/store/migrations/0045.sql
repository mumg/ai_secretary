CREATE TABLE plugin_resource_rules (
    plugin_id VARCHAR(128) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    prefix TEXT NOT NULL,
    resource_type VARCHAR(16) NOT NULL,
    operations JSONB NOT NULL,
    active BOOLEAN NOT NULL DEFAULT true,
    PRIMARY KEY (plugin_id, prefix)
);
CREATE INDEX ix_plugin_resource_rules_active ON plugin_resource_rules(active);

CREATE TABLE external_resource_contexts (
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    reference TEXT NOT NULL,
    plugin_id VARCHAR(128) REFERENCES plugin_installations(id) ON DELETE SET NULL,
    resource_type VARCHAR(16) NOT NULL,
    relation VARCHAR(16) NOT NULL DEFAULT 'references',
    parent_reference TEXT,
    depth SMALLINT NOT NULL DEFAULT 0,
    source_hash TEXT,
    state VARCHAR(24) NOT NULL DEFAULT 'CHECK_PENDING',
    claim_id UUID,
    lease_until TIMESTAMPTZ,
    resource JSONB,
    detail TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (event_id, reference)
);
CREATE INDEX ix_external_resource_claim ON external_resource_contexts(plugin_id,state,lease_until);

CREATE TABLE plugin_resource_searches (
    id UUID PRIMARY KEY,
    plugin_id VARCHAR(128) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    query TEXT NOT NULL,
    state VARCHAR(24) NOT NULL DEFAULT 'PENDING',
    claim_id UUID,
    lease_until TIMESTAMPTZ,
    results JSONB,
    detail TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ix_plugin_resource_search_claim ON plugin_resource_searches(plugin_id,state,lease_until);
