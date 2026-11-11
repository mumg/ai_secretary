ALTER TABLE tasks ADD COLUMN merged_into_id uuid REFERENCES tasks(id);
ALTER TABLE tasks ADD COLUMN merged_at timestamptz;
ALTER TABLE tasks ADD CONSTRAINT task_merge_not_self CHECK(merged_into_id IS DISTINCT FROM id);
ALTER TABLE tasks ADD CONSTRAINT task_merge_closed CHECK(merged_into_id IS NULL OR status='CANCELLED');
CREATE INDEX tasks_merged_into ON tasks(merged_into_id) WHERE merged_into_id IS NOT NULL;
-- Keep original records and link provenance independently of the combined view.
CREATE TABLE task_merges (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 primary_id uuid NOT NULL REFERENCES tasks(id),
 duplicate_id uuid NOT NULL UNIQUE REFERENCES tasks(id),
 primary_snapshot jsonb NOT NULL,
 duplicate_snapshot jsonb NOT NULL,
 links_snapshot jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
