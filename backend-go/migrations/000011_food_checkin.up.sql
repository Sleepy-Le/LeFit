ALTER TABLE user_profiles
    ADD COLUMN sticker_style VARCHAR(16) NOT NULL DEFAULT 'pixel'
        COMMENT 'pixel/cutout' AFTER daily_protein_target_g;

ALTER TABLE chat_messages
    ADD COLUMN image_file_id BIGINT UNSIGNED NULL AFTER content,
    ADD KEY idx_chat_messages_image_file (image_file_id),
    ADD CONSTRAINT fk_chat_messages_image_file
        FOREIGN KEY (image_file_id) REFERENCES files (id) ON DELETE RESTRICT;

CREATE TABLE food_checkins (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    request_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL
        COMMENT '客户端请求标识，服务端幂等键',
    meal VARCHAR(16) NOT NULL COMMENT 'breakfast/lunch/dinner/snack',
    occurred_at DATETIME(3) NOT NULL,
    checkin_date DATE NOT NULL
        COMMENT '由服务端按 Asia/Shanghai 从 occurred_at 派生',
    total_calories_min INT UNSIGNED NOT NULL,
    total_calories_max INT UNSIGNED NOT NULL,
    protein_g_min DECIMAL(7, 1) NULL,
    protein_g_max DECIMAL(7, 1) NULL,
    carbs_g_min DECIMAL(7, 1) NULL,
    carbs_g_max DECIMAL(7, 1) NULL,
    fat_g_min DECIMAL(7, 1) NULL,
    fat_g_max DECIMAL(7, 1) NULL,
    original_file_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_food_checkins_request (user_id, request_id),
    KEY idx_food_checkins_user_date (user_id, checkin_date, id),
    KEY idx_food_checkins_user_time (user_id, occurred_at, id),
    KEY idx_food_checkins_original_file (original_file_id),
    CONSTRAINT fk_food_checkins_user
        FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_food_checkins_original_file
        FOREIGN KEY (original_file_id) REFERENCES files (id) ON DELETE RESTRICT,
    CONSTRAINT chk_food_checkins_calories
        CHECK (total_calories_min <= total_calories_max),
    CONSTRAINT chk_food_checkins_meal
        CHECK (meal IN ('breakfast', 'lunch', 'dinner', 'snack'))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE food_checkin_items (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    checkin_id BIGINT UNSIGNED NOT NULL,
    item_key VARCHAR(32) NOT NULL,
    item_name VARCHAR(100) NOT NULL,
    category VARCHAR(16) NOT NULL COMMENT 'food/non_food',
    sticker_file_id BIGINT UNSIGNED NULL,
    portion_value DECIMAL(8, 2) NULL,
    portion_unit VARCHAR(32) NULL,
    calories_min INT UNSIGNED NULL,
    calories_max INT UNSIGNED NULL,
    protein_g_min DECIMAL(7, 1) NULL,
    protein_g_max DECIMAL(7, 1) NULL,
    carbs_g_min DECIMAL(7, 1) NULL,
    carbs_g_max DECIMAL(7, 1) NULL,
    fat_g_min DECIMAL(7, 1) NULL,
    fat_g_max DECIMAL(7, 1) NULL,
    confidence DECIMAL(4, 3) NULL COMMENT '0.000–1.000，真实识别置信度',
    source VARCHAR(16) NOT NULL COMMENT 'recognition/user_corrected',
    position_x DECIMAL(6, 5) NOT NULL DEFAULT 0.50000,
    position_y DECIMAL(6, 5) NOT NULL DEFAULT 0.50000,
    scale DECIMAL(6, 3) NOT NULL DEFAULT 1.000,
    rotation DECIMAL(6, 2) NOT NULL DEFAULT 0.00,
    z_index INT NOT NULL DEFAULT 0,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3)
        ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_food_checkin_items_checkin (checkin_id, id),
    KEY idx_food_checkin_items_sticker (sticker_file_id),
    CONSTRAINT fk_food_checkin_items_checkin
        FOREIGN KEY (checkin_id) REFERENCES food_checkins (id) ON DELETE CASCADE,
    CONSTRAINT fk_food_checkin_items_sticker
        FOREIGN KEY (sticker_file_id) REFERENCES files (id) ON DELETE RESTRICT,
    CONSTRAINT chk_food_checkin_items_category
        CHECK (category IN ('food', 'non_food')),
    CONSTRAINT chk_food_checkin_items_source
        CHECK (source IN ('recognition', 'user_corrected')),
    CONSTRAINT chk_food_checkin_items_calories
        CHECK (calories_min IS NULL OR calories_max IS NULL
               OR calories_min <= calories_max),
    CONSTRAINT chk_food_checkin_items_position
        CHECK (position_x BETWEEN 0 AND 1
           AND position_y BETWEEN 0 AND 1),
    CONSTRAINT chk_food_checkin_items_scale
        CHECK (scale > 0),
    CONSTRAINT chk_food_checkin_items_non_food_nutrition
        CHECK (category <> 'non_food'
               OR (calories_min IS NULL AND calories_max IS NULL
                   AND protein_g_min IS NULL AND protein_g_max IS NULL
                   AND carbs_g_min IS NULL AND carbs_g_max IS NULL
                   AND fat_g_min IS NULL AND fat_g_max IS NULL))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;