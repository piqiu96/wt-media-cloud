ALTER TABLE operations_files
    ADD COLUMN bucket_key VARCHAR(63) NOT NULL DEFAULT '' AFTER content_type,
    ADD COLUMN thumbnail_key VARCHAR(1024) NULL AFTER object_key;
