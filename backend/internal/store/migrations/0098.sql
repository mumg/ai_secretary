ALTER TABLE wf_reviews ADD COLUMN choice JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE wf_reviews ADD COLUMN answer JSONB NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE person_directory ADD COLUMN close_circle_pinned BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE person_communications (
 person_id UUID NOT NULL REFERENCES person_directory(id) ON DELETE CASCADE,
 event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
 occurred_at TIMESTAMPTZ NOT NULL,
 direction TEXT NOT NULL,
 PRIMARY KEY(person_id,event_id)
);
CREATE INDEX person_communications_recent ON person_communications(person_id,occurred_at DESC);
ALTER TABLE wf_definitions ADD COLUMN callable BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE wf_definitions ADD COLUMN input_schema JSONB NOT NULL DEFAULT '{"type":"object"}'::jsonb;
