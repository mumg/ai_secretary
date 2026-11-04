-- Exclude existing generated copies without queuing unrelated correspondence.
-- Preserve the historical result and meeting-summary provenance.
UPDATE communication_events
SET analysis_state='SKIPPED',analysis_error=NULL,next_analysis_at=NULL,
 analysis_result=coalesce(analysis_result::jsonb,'{}'::jsonb) || jsonb_build_object(
  'skipped',true,'filter',jsonb_build_object('kind','secretary_generated_mail',
   'value',btrim(coalesce(raw_headers::jsonb->>'X-AI-Secretary-Mail-ID','')))),
 updated_at=now()
WHERE event_type='email' AND (
 (direction='OUTGOING' AND btrim(coalesce(raw_headers::jsonb->>'X-AI-Secretary-Mail-ID',''))<>'')
 OR analysis_result::jsonb->>'generated_meeting_summary'='true'
);
