ALTER TABLE plugin_installations
    ADD COLUMN package_id VARCHAR(128),
    ADD COLUMN capability_id VARCHAR(128),
    ADD COLUMN is_template BOOLEAN NOT NULL DEFAULT false;

UPDATE plugin_installations SET package_id=id WHERE package_id IS NULL;
ALTER TABLE plugin_installations ALTER COLUMN package_id SET NOT NULL;
CREATE INDEX ix_plugin_installations_package ON plugin_installations(package_id);
