CREATE TABLE user_profiles (
    user_id BIGINT UNSIGNED NOT NULL,
    gender VARCHAR(16) NOT NULL,
    birth_year SMALLINT UNSIGNED NOT NULL,
    height_cm DECIMAL(5, 1) NOT NULL,
    current_weight_kg DECIMAL(5, 1) NOT NULL,
    body_fat_pct DECIMAL(4, 1) NULL,
    target_weight_kg DECIMAL(5, 1) NULL,
    experience_level VARCHAR(16) NOT NULL,
    goal VARCHAR(20) NOT NULL,
    weekly_training_days TINYINT UNSIGNED NOT NULL,
    session_duration_min SMALLINT UNSIGNED NOT NULL,
    available_equipment JSON NULL,
    daily_calorie_target_kcal INT UNSIGNED NULL,
    daily_protein_target_g INT UNSIGNED NULL,
    injury_status VARCHAR(16) NOT NULL DEFAULT 'unconfirmed',
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (user_id),
    CONSTRAINT fk_user_profiles_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE user_body_metrics (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    weight_kg DECIMAL(5, 1) NULL,
    body_fat_pct DECIMAL(4, 1) NULL,
    recorded_at DATETIME(3) NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_body_metrics_user_recorded (user_id, recorded_at, id),
    CONSTRAINT fk_body_metrics_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;

CREATE TABLE user_conditions (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    body_part VARCHAR(64) NOT NULL,
    description VARCHAR(500) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'active',
    restricted_movements JSON NULL,
    doctor_advice_summary VARCHAR(1000) NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_conditions_user_status (user_id, status, id),
    CONSTRAINT fk_conditions_user FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci;