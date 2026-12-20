CREATE TABLE daily_states (
    user_id BIGINT UNSIGNED NOT NULL,
    state_date CHAR(10) CHARACTER SET ascii NOT NULL,
    source ENUM('manual') NOT NULL DEFAULT 'manual',
    answers JSON NOT NULL,
    diet_complete BOOLEAN NULL,
    food_version CHAR(64) CHARACTER SET ascii NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    updated_at DATETIME(3) NOT NULL,
    PRIMARY KEY (user_id, state_date),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE INDEX idx_pose_user_started ON pose_sessions(user_id,started_at);
