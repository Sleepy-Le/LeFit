ALTER TABLE files
    CHANGE COLUMN storage_path object_key VARCHAR(512) NOT NULL,
    ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'ready' COMMENT 'pending/ready/failed/expired' AFTER size_bytes,
    ADD COLUMN error_key VARCHAR(64) NOT NULL DEFAULT '' AFTER status,
    ADD COLUMN width INT UNSIGNED NOT NULL DEFAULT 0 AFTER error_key,
    ADD COLUMN height INT UNSIGNED NOT NULL DEFAULT 0 AFTER width,
    ADD COLUMN confirmed_at DATETIME(3) NULL AFTER height,
    ADD COLUMN deleted_at DATETIME(3) NULL AFTER confirmed_at,
    DROP INDEX uq_files_storage_path,
    ADD UNIQUE KEY uq_files_object_key (object_key),
    ADD KEY idx_files_status_created (status, created_at);