-- Field autosave and decisions share an optimistic revision for legacy reviews.
ALTER TABLE review_items ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
