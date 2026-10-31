-- Source connectors own downloads; converter plugins receive only these bytes.
CREATE TABLE source_file_extractions (
 id UUID PRIMARY KEY,
 source_plugin_id TEXT NOT NULL REFERENCES plugin_installations(id) ON DELETE CASCADE,
 source_id TEXT NOT NULL REFERENCES communication_sources(id) ON DELETE CASCADE,
 plugin_id TEXT NOT NULL,
 tool_id TEXT NOT NULL,
 digest TEXT NOT NULL,
 reader_key TEXT NOT NULL,
 filename TEXT NOT NULL,
 media_type TEXT NOT NULL,
 file_hash TEXT NOT NULL,
 payload BYTEA,
 run_id UUID REFERENCES wf_runs(id) ON DELETE SET NULL,
 state TEXT NOT NULL DEFAULT 'WAITING' CHECK(state IN ('WAITING','COMPLETED','FAILED')),
 result JSONB,
 error TEXT NOT NULL DEFAULT '',
 deadline TIMESTAMPTZ NOT NULL DEFAULT now()+interval '15 minutes',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(source_plugin_id,filename,file_hash,reader_key)
);
CREATE INDEX source_file_extractions_waiting ON source_file_extractions(state,deadline);
