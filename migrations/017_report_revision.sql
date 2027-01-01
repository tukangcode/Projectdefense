-- Compare-and-swap across admin forms, moderation and automatic expiry.
ALTER TABLE reports ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
