-- Connected folders index documents only by default; source code joins the
-- corpus per folder through the explicit include_code option.
ALTER TABLE rag_folders ADD COLUMN include_code boolean NOT NULL DEFAULT false;
