-- Replace sequential models with one connection per request type. Preserve the
-- first model and its numeric generation overrides; credentials remain intact.
ALTER TABLE llm_analysis_routes ADD COLUMN connection_id TEXT NOT NULL DEFAULT 'default';
UPDATE llm_analysis_routes
SET connection_id=COALESCE(NULLIF(steps->0->>'connection_id',''),'default'),
    settings=(settings || COALESCE(steps->0->'settings','{}'::jsonb)) - 'prompt_correction';
ALTER TABLE llm_analysis_routes DROP COLUMN steps;
DROP TABLE llm_cascade_waits;
UPDATE llm_connections SET settings=settings-'prompt_correction' WHERE settings ? 'prompt_correction';
UPDATE system_settings SET payload=(payload::jsonb-'llm_prompt_corrections') ||
    CASE WHEN payload::jsonb ? 'llm' THEN jsonb_build_object('llm',(payload::jsonb->'llm')-'prompt_correction') ELSE '{}'::jsonb END;
-- Keep recommendation history, but individual rules can no longer affect LLMs.
WITH previous AS (
 SELECT correction_id,status FROM llm_temporary_corrections WHERE scope='individual' AND status<>'manual_disabled' FOR UPDATE
), changed AS (
 UPDATE llm_temporary_corrections c SET status='manual_disabled',status_reason='Индивидуальные коррекции отключены',
     fix_id='',fixed_version='',status_changed_at=now()
 FROM previous p WHERE c.correction_id=p.correction_id RETURNING c.correction_id,p.status AS old_status
)
INSERT INTO llm_temporary_correction_history(correction_id,old_status,new_status,reason)
 SELECT correction_id,old_status,'manual_disabled','Индивидуальные коррекции отключены' FROM changed;
UPDATE diagnostic_recommendations SET status='superseded',decided_at=now()
 WHERE payload->>'scope'='individual' AND status IN ('offered','applied');
