-- Sprint C.23: user profiles.
--
-- Every account (citizen and staff) gets a basic profile: a short bio and an
-- optional avatar image stored through the standard upload pipeline.

ALTER TABLE users ADD COLUMN bio TEXT NOT NULL DEFAULT '';

ALTER TABLE users ADD COLUMN avatar_path TEXT NOT NULL DEFAULT '';
