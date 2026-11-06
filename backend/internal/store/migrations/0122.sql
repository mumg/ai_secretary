-- Opt-in analysis is independent from file format and from source-code indexing.
ALTER TABLE rag_folders ADD COLUMN analyze_documents BOOLEAN NOT NULL DEFAULT false;
