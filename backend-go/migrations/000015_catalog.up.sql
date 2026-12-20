CREATE TABLE catalog_revision (
    id TINYINT PRIMARY KEY,
    token CHAR(36) NOT NULL
) ENGINE=InnoDB;
INSERT INTO catalog_revision VALUES (1, UUID());

CREATE TABLE exercises (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    name VARCHAR(100) NOT NULL,
    aliases JSON NOT NULL,
    primary_muscles JSON NOT NULL,
    secondary_muscles JSON NOT NULL,
    bodyweight BOOLEAN NOT NULL DEFAULT FALSE,
    pattern VARCHAR(64) NOT NULL,
    steps TEXT NOT NULL,
    source VARCHAR(500) NOT NULL,
    pose_code VARCHAR(16) UNIQUE,
    seed_key VARCHAR(32) UNIQUE,
    status ENUM('draft','published') NOT NULL DEFAULT 'draft',
    CHECK (pose_code IN ('squat','pushup','plank')),
    KEY idx_exercise_status(status, name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE equipment_exercises (
    equipment_id BIGINT UNSIGNED NOT NULL,
    exercise_id BIGINT UNSIGNED NOT NULL,
    PRIMARY KEY(equipment_id,exercise_id),
    FOREIGN KEY (equipment_id) REFERENCES equipment(id) ON DELETE CASCADE,
    FOREIGN KEY (exercise_id) REFERENCES exercises(id) ON DELETE RESTRICT
) ENGINE=InnoDB;

ALTER TABLE equipment ADD COLUMN guide JSON NULL;
