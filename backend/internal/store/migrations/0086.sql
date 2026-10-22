-- Document terminology is independent of imported transcripts. Provenance
-- remains in terminology_evidence after a source document is withdrawn.
CREATE TABLE terminology_sources (
    document_id UUID PRIMARY KEY REFERENCES rag_documents(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL DEFAULT true,
    indexed_version TEXT,
    indexed_at TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE terminology_terms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical TEXT NOT NULL CHECK (length(btrim(canonical)) BETWEEN 2 AND 160),
    project_id UUID REFERENCES tags(id) ON DELETE SET NULL,
    kind TEXT NOT NULL DEFAULT 'term',
    description TEXT NOT NULL DEFAULT '',
    origin TEXT NOT NULL DEFAULT 'document' CHECK (origin IN ('document','manual')),
    status TEXT NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT','CONFIRMED','EXCLUDED')),
    revision INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX terminology_terms_identity ON terminology_terms(lower(canonical), coalesce(project_id, '00000000-0000-0000-0000-000000000000'::uuid));
CREATE TABLE terminology_variants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    term_id UUID NOT NULL REFERENCES terminology_terms(id) ON DELETE CASCADE,
    value TEXT NOT NULL CHECK (length(btrim(value)) BETWEEN 1 AND 160),
    kind TEXT NOT NULL CHECK (kind IN ('written','pronunciation','asr_error')),
    status TEXT NOT NULL DEFAULT 'HYPOTHESIS' CHECK (status IN ('HYPOTHESIS','CONFIRMED','EXCLUDED')),
    policy TEXT NOT NULL DEFAULT 'SUGGEST' CHECK (policy IN ('SUGGEST','AUTO','BLOCK')),
    origin TEXT NOT NULL CHECK (origin IN ('document','generated','manual')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(term_id,kind,value)
);
CREATE INDEX terminology_variants_lookup ON terminology_variants(lower(value));
CREATE TABLE terminology_evidence (
    term_id UUID NOT NULL REFERENCES terminology_terms(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    document_version TEXT NOT NULL,
    snippet TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT true,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(term_id,document_id)
);
CREATE INDEX terminology_evidence_document ON terminology_evidence(document_id);
CREATE TABLE transcript_utterances (
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    original_hash VARCHAR(64) NOT NULL,
    ordinal INTEGER NOT NULL,
    text TEXT NOT NULL,
    speaker_id TEXT,
    speaker_name TEXT,
    spoken_at TEXT,
    PRIMARY KEY(event_id,original_hash,ordinal)
);
CREATE TABLE transcript_corrections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    original_hash VARCHAR(64) NOT NULL,
    dictionary_hash TEXT NOT NULL,
    corrected_body TEXT NOT NULL,
    replacements JSONB NOT NULL DEFAULT '[]'::jsonb,
    ambiguous JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(event_id,original_hash,dictionary_hash)
);
CREATE TABLE transcript_correction_feedback (
    event_id UUID NOT NULL REFERENCES communication_events(id) ON DELETE CASCADE,
    correction_id UUID NOT NULL REFERENCES transcript_corrections(id) ON DELETE CASCADE,
    replacement_index INTEGER NOT NULL,
    accepted BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY(correction_id,replacement_index)
);
