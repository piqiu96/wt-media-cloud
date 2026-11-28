ALTER TABLE composite_outputs
    ADD COLUMN video_status VARCHAR(16) NOT NULL DEFAULT 'unknown',
    ADD COLUMN video_checked_at DATETIME(6) NULL,
    ADD CONSTRAINT chk_composite_output_video_status CHECK (video_status IN ('ready', 'failed', 'unknown'));

UPDATE composite_outputs
SET video_status = 'ready', video_checked_at = created_at
WHERE TRIM(object_key) <> '' AND file_size_bytes > 0 AND CHAR_LENGTH(sha256) = 64;
