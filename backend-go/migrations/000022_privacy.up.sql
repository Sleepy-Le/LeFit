CREATE TABLE privacy_events (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
 user_id BIGINT UNSIGNED NOT NULL,
 purpose VARCHAR(20) NOT NULL,
 version VARCHAR(32) NOT NULL,
 action ENUM('grant','deny','withdraw') NOT NULL,
 decided_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 KEY ix_privacy_owner(user_id,purpose,id),
 FOREIGN KEY(user_id) REFERENCES users(id)
) ENGINE=InnoDB;

-- Pre-existing memory consent did not cover this notice. Preserve the contents.
UPDATE memories m JOIN memory_settings s ON s.user_id=m.user_id
 SET m.version=m.version+1,m.state='pending',m.attempts=0,m.due=NOW(3)
 WHERE s.enabled=1 AND m.deleted=0;
UPDATE memory_settings SET enabled=0,consent=consent+1 WHERE enabled=1;
