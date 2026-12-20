CREATE TABLE memory_settings (
 user_id BIGINT UNSIGNED PRIMARY KEY,
 enabled BOOLEAN NOT NULL DEFAULT FALSE,
 consent BIGINT UNSIGNED NOT NULL DEFAULT 0,
 FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB;

-- A durable, coalescing outbox. Only the latest revision of each source can be claimed.
CREATE TABLE memories (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT UNSIGNED NOT NULL,
 consent BIGINT UNSIGNED NOT NULL,
 source ENUM('day','week','preference','feedback') NOT NULL,
 source_id VARCHAR(36) CHARACTER SET ascii NOT NULL,
 date_from CHAR(10) NOT NULL,
 date_to CHAR(10) NOT NULL,
 content VARCHAR(500) NOT NULL DEFAULT '',
 cycle_versions VARCHAR(512) NOT NULL DEFAULT '',
 version BIGINT UNSIGNED NOT NULL DEFAULT 1,
 deleted BOOLEAN NOT NULL DEFAULT FALSE,
 dirty BOOLEAN NOT NULL DEFAULT FALSE,
 state ENUM('pending','running','ready','retry','failed','clean') NOT NULL DEFAULT 'pending',
 attempts INT UNSIGNED NOT NULL DEFAULT 0,
 due DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 UNIQUE KEY uq_memory_source(user_id,source,source_id),
 KEY ix_memory_queue(state,due),
 KEY ix_memory_window(user_id,deleted,date_to,date_from),
 FOREIGN KEY(user_id) REFERENCES memory_settings(user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
