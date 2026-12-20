CREATE TABLE journal_pages (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT UNSIGNED NOT NULL,
    journal_date DATE NOT NULL,
    body TEXT NOT NULL,
    draft VARCHAR(300) NOT NULL,
    mood VARCHAR(16) NOT NULL,
    theme VARCHAR(16) NOT NULL,
    version BIGINT UNSIGNED NOT NULL,
    updated_at DATETIME(3) DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    UNIQUE KEY uq_journal_day (user_id, journal_date),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE journal_layers (
    page_id BIGINT UNSIGNED NOT NULL,
    layer_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    checkin_id BIGINT UNSIGNED NULL,
    file_id BIGINT UNSIGNED NULL,
    style VARCHAR(16) NOT NULL,
    content VARCHAR(300) NOT NULL,
    x DOUBLE NOT NULL,
    y DOUBLE NOT NULL,
    scale DOUBLE NOT NULL,
    rotation DOUBLE NOT NULL,
    z_index INT NOT NULL,
    PRIMARY KEY (page_id, layer_id),
    FOREIGN KEY (page_id) REFERENCES journal_pages(id) ON DELETE CASCADE,
    FOREIGN KEY (checkin_id) REFERENCES food_checkins(id) ON DELETE CASCADE,
    FOREIGN KEY (file_id) REFERENCES files(id) ON DELETE CASCADE,
    CHECK (x BETWEEN 0 AND 1 AND y BETWEEN 0 AND 1 AND scale > 0 AND scale <= 10)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE journal_polishes (
    user_id BIGINT UNSIGNED NOT NULL,
    journal_date DATE NOT NULL,
    digest BINARY(32) NOT NULL,
    result VARCHAR(300) NULL,
    PRIMARY KEY (user_id, journal_date, digest),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
