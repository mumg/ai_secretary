-- Tool packages own runtime identity and file grants without a data source.
ALTER TABLE plugin_installations ALTER COLUMN source_id DROP NOT NULL;
ALTER TABLE plugin_installations ADD CONSTRAINT plugin_source_or_tools
 CHECK (source_id IS NOT NULL OR coalesce(package_manifest->>'kind'='tools',false));
