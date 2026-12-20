ALTER TABLE food_checkins MODIFY original_file_id BIGINT UNSIGNED NULL;

ALTER TABLE food_checkin_items
    DROP CHECK chk_food_checkin_items_source,
    ADD CONSTRAINT chk_food_source_v13 CHECK (source IN ('recognition','user_corrected','manual'));

-- One active preview per original. Never store photo data or signed payloads here.
CREATE TABLE food_previews (
    file_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    user_id BIGINT UNSIGNED NOT NULL,
    session_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    revision BIGINT UNSIGNED NOT NULL DEFAULT 0,
    consumed BOOLEAN NOT NULL DEFAULT FALSE,
    CONSTRAINT fk_food_preview_file FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE,
    CONSTRAINT fk_food_preview_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;
