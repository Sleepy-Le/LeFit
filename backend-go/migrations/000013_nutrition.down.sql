-- Preflight: no manual records. If present keep v13 and restore the pre-upgrade
-- snapshot separately. Never synthesize an original_file_id or delete user data.
ALTER TABLE food_checkins MODIFY original_file_id BIGINT UNSIGNED NOT NULL;
ALTER TABLE food_checkin_items
    DROP CHECK chk_food_source_v13,
    ADD CONSTRAINT chk_food_checkin_items_source CHECK (source IN ('recognition','user_corrected'));
DROP TABLE food_previews;
