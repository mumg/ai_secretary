-- Existing installations may have omitted Ollama fields because they matched
-- the old defaults. Freeze that inheritance until the user selects a new source.
UPDATE system_settings
SET payload = (payload::jsonb || '{"legacy_local_llm_defaults":true}'::jsonb)::json;
