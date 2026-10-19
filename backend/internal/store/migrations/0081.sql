ALTER TABLE wf_definitions ADD COLUMN upstream_base JSONB;
ALTER TABLE wf_definitions ADD COLUMN upstream_version TEXT NOT NULL DEFAULT '';
ALTER TABLE wf_definitions ADD COLUMN pending_update JSONB;
-- Recover the exact package baseline before the next package upload replaces
-- its manifest. Published/user-edited graphs are deliberately not the baseline.
UPDATE wf_definitions d SET
 upstream_base=jsonb_build_object('name',entry->'name','description',coalesce(entry->'description','""'::jsonb),'graph',entry->'graph'),
 upstream_version=coalesce(p.package_version,'')
FROM plugin_installations p CROSS JOIN LATERAL jsonb_array_elements(coalesce(p.package_manifest->'workflow_definitions','[]'::jsonb)) entry
WHERE d.owner_plugin_id=p.id AND d.id='package.'||p.id||'.'||(entry->>'id');

ALTER TABLE wf_definitions ADD COLUMN deleted_at TIMESTAMPTZ;
