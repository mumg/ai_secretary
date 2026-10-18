ALTER TABLE workflow_runs DROP CONSTRAINT workflow_runs_state_check;
ALTER TABLE workflow_runs ADD CHECK(state IN ('PENDING','RUNNING','WAITING_REVIEW','COMPLETED','FAILED','STALE'));
CREATE TABLE review_items (
    id UUID PRIMARY KEY,
    category TEXT NOT NULL CHECK(category IN ('mail','task','other')),
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    payload JSONB NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'PENDING' CHECK(status IN ('PENDING','APPROVED','REJECTED')),
    run_id UUID REFERENCES workflow_runs(id) ON DELETE CASCADE,
    step TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    decided_at TIMESTAMPTZ,
    UNIQUE(run_id,step)
);
CREATE INDEX review_pending ON review_items(created_at,id) WHERE status='PENDING';
CREATE TRIGGER realtime_change AFTER INSERT OR UPDATE OR DELETE ON review_items FOR EACH ROW EXECUTE FUNCTION improver_notify_change('review');
CREATE TRIGGER review_change AFTER UPDATE ON workflow_runs FOR EACH ROW EXECUTE FUNCTION improver_notify_change('review');
