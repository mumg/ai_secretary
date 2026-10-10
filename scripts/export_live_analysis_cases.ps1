# Run on a Windows AI Secretary host. Redirect stdout to a private JSON file
# outside the checkout; the export contains unredacted messages and documents.
$ErrorActionPreference='Stop'
$env:PGPASSWORD=(Get-Content 'C:\ProgramData\AI Secretary\secrets\database-password' -Raw).Trim()
$psql='C:\Program Files\AI Secretary\postgres\bin\psql.exe'
$sql=@'
WITH first_case AS (
 SELECT event_id AS id,reference FROM external_document_analysis_runs
 ORDER BY (status='running') DESC,total_notes DESC,updated_at DESC LIMIT 1
), second_case AS (
 SELECT e.id,(SELECT r.reference FROM external_resource_contexts r
   WHERE r.event_id=e.id AND r.state='READY' ORDER BY length(r.resource->>'content') DESC LIMIT 1) AS reference
 FROM communication_events e
 WHERE NOT EXISTS (SELECT 1 FROM first_case f WHERE f.id=e.id) AND e.event_type='email'
 AND e.analysis_state IN ('PENDING','PROCESSING','FAILED')
 AND EXISTS (SELECT 1 FROM external_resource_contexts r WHERE r.event_id=e.id AND r.state='READY' AND length(r.resource->>'content')>4000)
 ORDER BY e.analysis_attempts DESC,length(e.body) DESC LIMIT 1
), chosen AS (
 SELECT 'large_document'::text AS label,id,reference FROM first_case
 UNION ALL SELECT 'message_retry'::text,id,reference FROM second_case
)
SELECT jsonb_build_object(
 'cases',coalesce((SELECT jsonb_agg(jsonb_build_object(
   'label',c.label,
   'target_reference',c.reference,
   'event',jsonb_build_object('id',e.id,'source_type',e.source_type,'event_type',e.event_type,'direction',e.direction,'subject',e.subject,'author',e.author,'participants',e.participants,'body',e.body,'occurred_at',e.occurred_at,'source_id',e.source_id,'thread_external_id',e.thread_external_id),
   'resources',coalesce((SELECT jsonb_agg(jsonb_build_object('reference',r.reference,'relation',r.relation,'parent_reference',r.parent_reference,'resource_type',r.resource_type,'plugin_id',r.plugin_id,'state',r.state,'resource',r.resource) ORDER BY r.depth,r.reference) FROM external_resource_contexts r WHERE r.event_id=e.id AND r.state='READY'),'[]'::jsonb),
   'attachments',coalesce((SELECT jsonb_agg(jsonb_build_object('filename',a.filename,'text',a.extracted_text)) FROM attachments a WHERE a.event_id=e.id AND a.extraction_state='EXTRACTED'),'[]'::jsonb),
   'prior',coalesce((SELECT jsonb_agg(jsonb_build_object('subject',p.subject,'author',p.author,'direction',p.direction,'body',p.body,'participants',p.participants,'occurred_at',p.occurred_at,'semantic_summary',p.semantic_summary) ORDER BY p.occurred_at DESC) FROM (SELECT subject,author,direction,body,participants,occurred_at,semantic_summary FROM communication_events WHERE source_id=e.source_id AND thread_external_id=e.thread_external_id AND (occurred_at,id)<(e.occurred_at,e.id) ORDER BY occurred_at DESC,id DESC LIMIT 8) p),'[]'::jsonb),
   'active_tasks',coalesce((SELECT jsonb_agg(jsonb_build_object('id',t.id,'title',t.title,'status',t.status,'priority',t.priority,'due_at',t.due_at,'description',t.description,'evidence',t.evidence)) FROM tasks t JOIN communication_events te ON te.id=t.source_event_id WHERE te.source_id=e.source_id AND te.thread_external_id=e.thread_external_id AND t.status NOT IN ('CANCELLED','COMPLETED')),'[]'::jsonb),
   'source_addresses',coalesce((SELECT jsonb_build_array(s.settings->>'primary_smtp_address',s.settings->>'username') FROM communication_sources s WHERE s.id=e.source_id),'[]'::jsonb),
   'saved_notes',coalesce((SELECT jsonb_agg(jsonb_build_object('reference',s.reference,'stage',s.stage,'key',s.item_key,'result',s.result) ORDER BY s.stage,s.item_key) FROM external_document_analysis_steps s WHERE s.event_id=e.id AND s.stage='notes'),'[]'::jsonb)
 )) FROM chosen c JOIN communication_events e ON e.id=c.id),'[]'::jsonb),
 'settings',(SELECT jsonb_build_object('identity',payload->'identity','work_role',payload->'work_role','relationships',payload->'relationships','calendar',payload->'calendar','server',jsonb_build_object('timezone',payload->'server'->'timezone')) FROM system_settings WHERE id=1)
)::text
'@
& $psql -X -h 127.0.0.1 -p 15432 -U improver -d improver -At -v ON_ERROR_STOP=1 -c $sql
if ($LASTEXITCODE -ne 0) { throw 'Export query failed' }
Remove-Item Env:PGPASSWORD
