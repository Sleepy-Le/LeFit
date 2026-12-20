CREATE TABLE training_plans (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    assistant_message_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    goal VARCHAR(32) NOT NULL,
    experience_level VARCHAR(16) NOT NULL,
    weekly_training_days TINYINT UNSIGNED NOT NULL,
    session_duration_min SMALLINT UNSIGNED NOT NULL,
    cycle_weeks TINYINT UNSIGNED NOT NULL,
    split_type VARCHAR(64) NOT NULL,
    planned_sessions SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    planned_sets INT UNSIGNED NOT NULL DEFAULT 0,
    rule_version VARCHAR(32) NULL,
    plan_json JSON NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'generated' COMMENT 'generated/adopted',
    adopted_at DATETIME(3) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    UNIQUE KEY uq_training_plans_assistant_message (assistant_message_id),
    KEY idx_training_plans_user_list (user_id, status, created_at, id),
    KEY idx_training_plans_user_adopted (user_id, status, adopted_at, id),
    CONSTRAINT fk_training_plans_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

ALTER TABLE chat_messages
    ADD COLUMN structured_result JSON NULL AFTER content,
    ADD COLUMN plan_id BIGINT UNSIGNED NULL AFTER structured_result;