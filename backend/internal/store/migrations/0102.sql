CREATE TABLE installed_skills (
 id TEXT PRIMARY KEY,
 description TEXT NOT NULL,
 instructions TEXT NOT NULL,
 metadata JSONB NOT NULL DEFAULT '{}',
 requirements JSONB NOT NULL DEFAULT '{}',
 digest TEXT NOT NULL,
 enabled BOOLEAN NOT NULL DEFAULT true,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE skill_files (
 id UUID PRIMARY KEY,
 skill_id TEXT NOT NULL REFERENCES installed_skills(id) ON DELETE CASCADE,
 path TEXT NOT NULL,
 media_type TEXT NOT NULL,
 size_bytes INTEGER NOT NULL,
 sha256 TEXT NOT NULL,
 content BYTEA NOT NULL,
 UNIQUE(skill_id,path)
);
