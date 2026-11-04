-- Method references belong to the saved artifact, independently of a chat turn.
ALTER TABLE chat_context_items ADD COLUMN skill_refs JSONB NOT NULL DEFAULT '[]';
