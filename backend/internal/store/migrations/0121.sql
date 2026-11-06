-- Immutable editor files share an optimistic concurrency head. The format and
-- all document semantics belong to the installed plugin.
CREATE TABLE plugin_editor_documents (
 id UUID PRIMARY KEY,
 plugin_id TEXT NOT NULL,
 editor_id TEXT NOT NULL,
 current_file_id UUID NOT NULL REFERENCES plugin_files(id),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0)
);
CREATE TABLE plugin_editor_versions (
 file_id UUID PRIMARY KEY REFERENCES plugin_files(id) ON DELETE CASCADE,
 document_id UUID NOT NULL REFERENCES plugin_editor_documents(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL CHECK(revision>0),
 UNIQUE(document_id,revision)
);
CREATE TABLE plugin_editor_previews (
 source_file_id UUID NOT NULL REFERENCES plugin_files(id) ON DELETE CASCADE,
 position INTEGER NOT NULL,
 image_file_id UUID NOT NULL REFERENCES plugin_files(id),
 title TEXT NOT NULL,
 PRIMARY KEY(source_file_id,position)
);
