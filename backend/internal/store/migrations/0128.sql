CREATE TABLE chat_skill_preferences (
 session_id uuid NOT NULL REFERENCES chat_sessions(id) ON DELETE CASCADE,
 skill_id text NOT NULL REFERENCES installed_skills(id) ON DELETE CASCADE,
 active boolean NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(session_id,skill_id)
);
