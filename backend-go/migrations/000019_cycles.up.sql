CREATE TABLE training_cycles (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT UNSIGNED NOT NULL,
 plan_id BIGINT UNSIGNED NOT NULL,
 start_date CHAR(10) NOT NULL,
 end_date CHAR(10) NOT NULL,
 weekdays JSON NOT NULL,
 minutes INT NOT NULL,
 ended_at DATETIME(3) NULL,
 active_owner BIGINT UNSIGNED GENERATED ALWAYS AS (IF(ended_at IS NULL,user_id,NULL)) VIRTUAL,
 UNIQUE KEY uq_cycle_owner(active_owner),
 KEY idx_cycle_history(user_id,id),
 FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
 FOREIGN KEY (plan_id) REFERENCES training_plans(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cycle_slots (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 cycle_id BIGINT UNSIGNED NOT NULL,
 week_no INT NOT NULL,
 day_index INT NOT NULL,
 focus VARCHAR(100) NOT NULL,
 version INT UNSIGNED NOT NULL,
 scheduled CHAR(10) NOT NULL,
 state ENUM('pending','rest','skipped','started') NOT NULL,
 targets JSON NOT NULL,
 workout_id BIGINT UNSIGNED NULL,
 UNIQUE KEY uq_cycle_date(cycle_id,scheduled),
 UNIQUE KEY uq_cycle_workout(workout_id),
 FOREIGN KEY(cycle_id) REFERENCES training_cycles(id) ON DELETE CASCADE,
 FOREIGN KEY(workout_id) REFERENCES workouts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE cycle_events (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 cycle_id BIGINT UNSIGNED NOT NULL,
 slot_id BIGINT UNSIGNED NULL,
 action VARCHAR(16) NOT NULL,
 version INT UNSIGNED NOT NULL,
 proposal JSON NULL,
 created_at DATETIME(3) NOT NULL,
 KEY idx_cycle_events(cycle_id,id),
 FOREIGN KEY(cycle_id) REFERENCES training_cycles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
