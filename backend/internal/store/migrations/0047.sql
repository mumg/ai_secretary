ALTER TABLE plugin_resource_rules ADD COLUMN pattern TEXT NOT NULL DEFAULT '';
UPDATE plugin_resource_rules SET active=false;
