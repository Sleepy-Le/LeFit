CREATE TABLE workouts (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT UNSIGNED NOT NULL,
    start_key CHAR(36) CHARACTER SET ascii NOT NULL,
    plan_id BIGINT UNSIGNED NULL,
    plan_version VARCHAR(80) NULL,
    cycle_week TINYINT NULL,
    day_index TINYINT NULL,
    title VARCHAR(150) NOT NULL,
    training_date CHAR(10) NOT NULL,
    started_at DATETIME(3) NOT NULL,
    paused_at DATETIME(3) NULL,
    paused_ms BIGINT NOT NULL DEFAULT 0,
    rest_until DATETIME(3) NULL,
    ended_at DATETIME(3) NULL,
    status ENUM('active','paused','finished','abandoned') NOT NULL,
    open_owner BIGINT UNSIGNED GENERATED ALWAYS AS
        (IF(status IN ('active','paused'),user_id,NULL)) VIRTUAL,
    version INT UNSIGNED NOT NULL,
    last_digest CHAR(64) NOT NULL DEFAULT '',
    feedback VARCHAR(500) NOT NULL DEFAULT '',
    planned_sets INT NOT NULL DEFAULT 0,
    completed_sets INT NOT NULL DEFAULT 0,
    effective_sets INT NOT NULL DEFAULT 0,
    skipped_sets INT NOT NULL DEFAULT 0,
    volume_kg DECIMAL(18,2) NULL,
    elapsed_seconds BIGINT NOT NULL DEFAULT 0,
    UNIQUE KEY uq_open_owner(open_owner),
    UNIQUE KEY uq_workout_retry(user_id,start_key),
    KEY idx_workout_date(user_id,status,training_date,id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (plan_id) REFERENCES training_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE workout_moves (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    workout_id BIGINT UNSIGNED NOT NULL,
    target JSON NULL,
    exercise_id BIGINT UNSIGNED NULL,
    name VARCHAR(150) NOT NULL,
    equipment_id BIGINT UNSIGNED NULL,
    equipment_name VARCHAR(150) NOT NULL DEFAULT '',
    replacement_reason VARCHAR(200) NOT NULL DEFAULT '',
    rest_seconds INT NOT NULL,
    KEY idx_move_history(exercise_id,workout_id),
    FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE workout_sets (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    move_id BIGINT UNSIGNED NOT NULL,
    status ENUM('pending','completed','skipped') NOT NULL,
    weight_kg DECIMAL(7,2) NULL,
    reps INT NULL,
    duration_seconds INT NULL,
    rpe DECIMAL(4,2) NULL,
    warmup BOOLEAN NOT NULL DEFAULT FALSE,
    bodyweight BOOLEAN NOT NULL DEFAULT FALSE,
    pose_session_id BIGINT UNSIGNED NULL,
    FOREIGN KEY (move_id) REFERENCES workout_moves(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE workout_revisions (
    workout_id BIGINT UNSIGNED NOT NULL,
    version INT UNSIGNED NOT NULL,
    snapshot JSON NOT NULL,
    created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (workout_id,version),
    FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
