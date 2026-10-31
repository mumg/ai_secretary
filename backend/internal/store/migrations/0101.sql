-- Transient inputs are visible only to the exact leased reader operation.
CREATE TABLE rag_file_extractions (
 id UUID PRIMARY KEY,
 folder_id UUID NOT NULL REFERENCES rag_folders(id) ON DELETE CASCADE,
 path TEXT NOT NULL,
 file_hash TEXT NOT NULL,
 reader_key TEXT NOT NULL,
 plugin_id TEXT NOT NULL,
 tool_id TEXT NOT NULL,
 digest TEXT NOT NULL,
 filename TEXT NOT NULL,
 media_type TEXT NOT NULL,
 payload BYTEA,
 modified_at TIMESTAMPTZ NOT NULL,
 run_id UUID REFERENCES wf_runs(id) ON DELETE SET NULL,
 state TEXT NOT NULL CHECK(state IN ('WAITING','COMPLETED','FAILED')),
 attempts INTEGER NOT NULL DEFAULT 1,
 retry_at TIMESTAMPTZ,
 deadline TIMESTAMPTZ NOT NULL DEFAULT now()+interval '15 minutes',
 error TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(folder_id,path)
);
CREATE INDEX rag_file_extractions_waiting ON rag_file_extractions(state,deadline);
