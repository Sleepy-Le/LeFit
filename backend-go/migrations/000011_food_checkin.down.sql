DROP TABLE IF EXISTS food_checkin_items;
DROP TABLE IF EXISTS food_checkins;

ALTER TABLE chat_messages
    DROP FOREIGN KEY fk_chat_messages_image_file,
    DROP INDEX idx_chat_messages_image_file,
    DROP COLUMN image_file_id;

ALTER TABLE user_profiles
    DROP COLUMN sticker_style;