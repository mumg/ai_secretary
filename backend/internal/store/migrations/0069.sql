ALTER TABLE plugin_installations ADD COLUMN is_adapter BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE plugin_installations ADD COLUMN adapter_id VARCHAR(128) REFERENCES plugin_installations(id) ON DELETE RESTRICT;
ALTER TABLE plugin_installations ADD COLUMN adapter_settings_migrated BOOLEAN NOT NULL DEFAULT false;
-- Preserve source identities and checkpoints; every old connection gets its own adapter.
INSERT INTO communication_sources(id,label,source_type,enabled,settings)
 SELECT 'adapter_'||md5(p.id),s.label,'plugin',s.enabled,'{}' FROM plugin_installations p
 JOIN communication_sources s ON s.id=p.source_id WHERE NOT p.is_template AND p.capability_id IS NOT NULL;
INSERT INTO plugin_installations(id,source_id,secret_encrypted,permissions,enabled,package_version,package_sha256,
 package_manifest,package_bytes,package_id,capability_id,is_adapter,configuration_completed_at)
 SELECT 'adp_'||md5(p.id),'adapter_'||md5(p.id),p.secret_encrypted,p.permissions,p.enabled,p.package_version,p.package_sha256,
 p.package_manifest,p.package_bytes,p.package_id,p.capability_id,true,p.configuration_completed_at
 FROM plugin_installations p WHERE NOT p.is_template AND p.capability_id IS NOT NULL AND NOT p.is_adapter;
UPDATE plugin_installations SET adapter_id='adp_'||md5(id)
 WHERE NOT is_template AND NOT is_adapter AND capability_id IS NOT NULL;
CREATE INDEX plugin_adapter_sources ON plugin_installations(adapter_id);
