-- Canonical people are anchored by explicit email, never by an inferred name.
CREATE TABLE person_directory (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 display_name TEXT NOT NULL DEFAULT '',
 primary_email TEXT NOT NULL UNIQUE,
 name_locked BOOLEAN NOT NULL DEFAULT false,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE person_aliases (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 person_id UUID NOT NULL REFERENCES person_directory(id) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('email','login','name','external_id')),
 value TEXT NOT NULL,
 normalized TEXT NOT NULL,
 source_id TEXT NOT NULL DEFAULT '',
 origin TEXT NOT NULL CHECK(origin IN ('source','manual')),
 UNIQUE(person_id,kind,normalized,source_id)
);
CREATE INDEX person_aliases_lookup ON person_aliases(kind,normalized,source_id);
CREATE UNIQUE INDEX person_aliases_email ON person_aliases(normalized) WHERE kind='email';
CREATE TABLE person_observations (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 source_id TEXT NOT NULL,
 identity_key TEXT NOT NULL,
 name TEXT NOT NULL DEFAULT '',
 login TEXT NOT NULL DEFAULT '',
 email TEXT NOT NULL DEFAULT '',
 external_id TEXT NOT NULL DEFAULT '',
 observed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(source_id,identity_key)
);
CREATE TABLE person_directory_imports (
 event_id UUID PRIMARY KEY REFERENCES communication_events(id) ON DELETE CASCADE,
 fingerprint TEXT NOT NULL,
 imported_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
