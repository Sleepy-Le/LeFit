ALTER TABLE files
    ADD COLUMN parent_file_id BIGINT UNSIGNED NULL AFTER owner_user_id,
    ADD COLUMN variant VARCHAR(16) NOT NULL DEFAULT 'original'
        COMMENT 'original/sticker' AFTER kind,
    ADD COLUMN purpose VARCHAR(32) NOT NULL DEFAULT 'legacy'
        COMMENT 'equipment_image/food_image/chat_image/knowledge_document/food_sticker/legacy'
        AFTER variant,
    ADD COLUMN sticker_style VARCHAR(16) NULL
        COMMENT 'pixel/cutout; original 为 NULL' AFTER purpose,
    ADD COLUMN style_version VARCHAR(32) NULL
        COMMENT '渲染参数与权重版本' AFTER sticker_style,
    ADD COLUMN sha256 CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL
        AFTER size_bytes,
    ADD COLUMN sticker_low_confidence TINYINT(1) NOT NULL DEFAULT 0 AFTER sha256,
    ADD COLUMN sticker_attempts TINYINT UNSIGNED NOT NULL DEFAULT 0 AFTER sticker_low_confidence,
    ADD COLUMN sticker_next_attempt_at DATETIME(3) NULL AFTER sticker_attempts,
    ADD COLUMN sticker_lease_expires_at DATETIME(3) NULL AFTER sticker_next_attempt_at,
    ADD COLUMN sticker_claimed_by VARCHAR(64) NULL AFTER sticker_lease_expires_at,
    ADD KEY idx_files_parent_variant (parent_file_id, variant),
    ADD KEY idx_files_sticker_claim (variant, status, sticker_next_attempt_at, id),
    ADD KEY idx_files_purpose_created (purpose, created_at, id),
    ADD UNIQUE KEY uq_files_sticker_variant
        (parent_file_id, variant, sticker_style, style_version),
    ADD CONSTRAINT fk_files_parent
        FOREIGN KEY (parent_file_id) REFERENCES files (id) ON DELETE RESTRICT;