-- Sprint C.15: public citizen report form + moderation.
--
-- Citizens submit through /lapor. Their report lands as status
-- 'belum_diverifikasi' and is hidden from the public map until an admin
-- approves it. These columns keep the reporter's identity/contact separate from
-- the public description, and record the moderation decision.

ALTER TABLE reports ADD COLUMN reporter_name TEXT;
ALTER TABLE reports ADD COLUMN reporter_contact TEXT;
ALTER TABLE reports ADD COLUMN moderation_note TEXT;

-- Moderation queue lookup: pending reports, newest first.
CREATE INDEX IF NOT EXISTS idx_reports_pending
    ON reports(status, created_at);
