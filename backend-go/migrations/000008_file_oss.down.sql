ALTER TABLE files
    DROP INDEX idx_files_status_created,
    DROP INDEX uq_files_object_key,
    DROP COLUMN deleted_at,
    DROP COLUMN confirmed_at,
    DROP COLUMN height,
    DROP COLUMN width,
    DROP COLUMN error_key,
    DROP COLUMN status,
    CHANGE COLUMN object_key storage_path VARCHAR(255) NOT NULL,
    ADD UNIQUE KEY uq_files_storage_path (storage_path);