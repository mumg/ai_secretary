ALTER TABLE meeting_result_mailings ADD COLUMN inline_images JSONB NOT NULL DEFAULT '[]'::jsonb;
