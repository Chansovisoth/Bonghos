ALTER TABLE invitations ADD COLUMN enrollment_hash TEXT;
ALTER TABLE invitations ADD COLUMN enrollment_expires TEXT;
ALTER TABLE users ADD COLUMN last_totp_step INTEGER NOT NULL DEFAULT -1;
