CREATE TABLE workflow_runs (
    id UUID PRIMARY KEY,
    source_plugin_id VARCHAR(110) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    workflow_plugin_id VARCHAR(110) NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
    workflow_digest TEXT NOT NULL,
    external_id TEXT NOT NULL,
    revision TEXT NOT NULL,
    input JSONB NOT NULL,
    checkpoint JSONB NOT NULL DEFAULT '{}',
    result JSONB,
    state TEXT NOT NULL DEFAULT 'PENDING' CHECK(state IN ('PENDING','RUNNING','COMPLETED','FAILED','STALE')),
    lease_token UUID,
    lease_until TIMESTAMPTZ,
    attempts INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT '',
    next_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(source_plugin_id, workflow_plugin_id, external_id, revision)
);
CREATE INDEX workflow_runs_pending ON workflow_runs(workflow_plugin_id,next_at);
CREATE TABLE workflow_data_requests (
    id UUID PRIMARY KEY,
    run_id UUID NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
    step TEXT NOT NULL,
    operation TEXT NOT NULL,
    arguments JSONB NOT NULL,
    result JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(run_id,step)
);

-- Preserve the user's model cascade when MR analysis moves to the workflow.
INSERT INTO llm_analysis_routes(id,steps,settings)
 SELECT 'plugin:mr_review_workflow:code_review',steps,settings FROM llm_analysis_routes
 WHERE id='plugin:gitlab_resources:gitlab_mr_review' ON CONFLICT(id) DO NOTHING;
