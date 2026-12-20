ALTER TABLE journal_pages ADD COLUMN draft_origin VARCHAR(24) NOT NULL DEFAULT 'unknown';
ALTER TABLE user_profiles ADD COLUMN target_origin VARCHAR(24) NOT NULL DEFAULT 'unknown',
 ADD COLUMN target_message_id VARCHAR(36) NOT NULL DEFAULT '';
