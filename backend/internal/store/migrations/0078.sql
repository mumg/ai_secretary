-- Definitions and execution journals are deliberately separate from domain data.
CREATE TABLE wf_definitions (
 id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
 draft JSONB NOT NULL, draft_revision INTEGER NOT NULL DEFAULT 1,
 published_version INTEGER NOT NULL DEFAULT 0, enabled BOOLEAN NOT NULL DEFAULT true,
 builtin BOOLEAN NOT NULL DEFAULT false, updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE wf_versions (
 definition_id TEXT NOT NULL REFERENCES wf_definitions(id), version INTEGER NOT NULL,
 graph JSONB NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 PRIMARY KEY(definition_id,version)
);
CREATE TABLE wf_runs (
 id UUID PRIMARY KEY, definition_id TEXT NOT NULL REFERENCES wf_definitions(id),
 version INTEGER NOT NULL, graph JSONB NOT NULL, input JSONB NOT NULL, output JSONB NOT NULL,
 mode TEXT NOT NULL CHECK(mode IN ('live','simulation')),
 sandbox_schema TEXT NOT NULL DEFAULT '', root_schema TEXT NOT NULL,
 state TEXT NOT NULL DEFAULT 'PENDING', error TEXT NOT NULL DEFAULT '',
 event_key TEXT NOT NULL, object_type TEXT NOT NULL DEFAULT '', object_id TEXT NOT NULL DEFAULT '',
 parent_id UUID REFERENCES wf_runs(id), legacy_run_id UUID REFERENCES workflow_runs(id) ON DELETE SET NULL, start_node TEXT NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(definition_id,event_key,mode)
);
CREATE TABLE wf_steps (
 id UUID PRIMARY KEY, run_id UUID NOT NULL REFERENCES wf_runs(id) ON DELETE CASCADE,
 node_id TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'PENDING', input JSONB NOT NULL,
 output JSONB, selected_outputs JSONB NOT NULL DEFAULT '[]',
 attempts INTEGER NOT NULL DEFAULT 0, lease_token UUID, lease_until TIMESTAMPTZ,
 next_at TIMESTAMPTZ NOT NULL DEFAULT now(), error TEXT NOT NULL DEFAULT '',
 operation JSONB NOT NULL DEFAULT '{}', created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE(run_id,node_id)
);
CREATE INDEX wf_steps_ready ON wf_steps(next_at,created_at) WHERE state IN ('PENDING','RETRY','RUNNING');
CREATE TABLE wf_history (
 id BIGSERIAL PRIMARY KEY, run_id UUID NOT NULL REFERENCES wf_runs(id) ON DELETE CASCADE,
 step_id UUID REFERENCES wf_steps(id), kind TEXT NOT NULL, node_id TEXT NOT NULL DEFAULT '',
 data JSONB NOT NULL DEFAULT '{}', created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX wf_history_run ON wf_history(run_id,id);
CREATE TABLE wf_reviews (
 id UUID PRIMARY KEY, run_id UUID NOT NULL REFERENCES wf_runs(id) ON DELETE CASCADE,
 step_id UUID NOT NULL UNIQUE REFERENCES wf_steps(id), title TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '', kind TEXT NOT NULL DEFAULT 'step', envelope JSONB NOT NULL, revision INTEGER NOT NULL DEFAULT 1,
 state TEXT NOT NULL DEFAULT 'PENDING', decision_revision INTEGER,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX wf_reviews_pending ON wf_reviews(created_at) WHERE state='PENDING';
CREATE TABLE wf_sessions (
 id TEXT PRIMARY KEY DEFAULT 'settings', definition_id TEXT, run_id UUID REFERENCES wf_runs(id),
 view JSONB NOT NULL DEFAULT '{}', updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE communication_events ADD COLUMN wf_run_id UUID;
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON wf_reviews FOR EACH ROW EXECUTE FUNCTION improver_notify_change('review');
CREATE TRIGGER realtime_change AFTER UPDATE ON wf_runs FOR EACH ROW EXECUTE FUNCTION improver_notify_change('workflow');
