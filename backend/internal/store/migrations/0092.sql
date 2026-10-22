-- Preserve existing calculated readings without recalculating the dictionary.
ALTER TABLE terminology_terms ADD COLUMN generated_pronunciations JSONB NOT NULL DEFAULT '[]'::jsonb;
UPDATE terminology_terms t SET generated_pronunciations=COALESCE((
 SELECT jsonb_agg(value ORDER BY value) FROM terminology_variants v
 WHERE v.term_id=t.id AND v.origin='generated' AND v.kind='pronunciation'),'[]'::jsonb);
-- No future document scans are scheduled; source records/provenance stay local.
UPDATE terminology_sources SET enabled=false WHERE enabled;
