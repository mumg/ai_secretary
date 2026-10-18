ALTER TABLE rag_documents DROP CONSTRAINT rag_documents_kind_check;
ALTER TABLE rag_documents ADD CHECK(kind IN ('thread','result','file','memory','plugin'));
CREATE TABLE plugin_document_scans (
    plugin_id VARCHAR(128) PRIMARY KEY REFERENCES plugin_installations(id) ON DELETE CASCADE,
    scan_id UUID NOT NULL,
    configuration_hash TEXT NOT NULL,
    completed BOOLEAN NOT NULL DEFAULT false,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
