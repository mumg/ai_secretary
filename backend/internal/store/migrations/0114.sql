CREATE TABLE skill_catalogs (
 id UUID PRIMARY KEY,
 name TEXT NOT NULL,
 url TEXT NOT NULL UNIQUE,
 proxy JSONB NOT NULL DEFAULT '{}',
 plugin_id TEXT REFERENCES plugin_installations(id) ON DELETE SET NULL,
 provider TEXT NOT NULL DEFAULT 'url',
 access_token_cipher TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL DEFAULT 'pending',
 last_error TEXT NOT NULL DEFAULT '',
 scanned_at TIMESTAMPTZ,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE skill_catalog_items (
 catalog_id UUID NOT NULL REFERENCES skill_catalogs(id) ON DELETE CASCADE,
 item_key TEXT NOT NULL,
 name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '',
 source_url TEXT NOT NULL,
 digest TEXT NOT NULL DEFAULT '',
 metadata JSONB NOT NULL DEFAULT '{}',
 requirements JSONB NOT NULL DEFAULT '{}',
 error TEXT NOT NULL DEFAULT '',
 package_bytes BYTEA,
 PRIMARY KEY(catalog_id,item_key)
);
ALTER TABLE installed_skills ADD COLUMN origin_catalog_id UUID REFERENCES skill_catalogs(id) ON DELETE SET NULL;
ALTER TABLE installed_skills ADD COLUMN origin_url TEXT NOT NULL DEFAULT '';
