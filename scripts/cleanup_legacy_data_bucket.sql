-- One-time operational cleanup for legacy `data` bucket references (ADR-0002 / CHG-20261211-011).
-- Review and run against dev/test or staging MySQL when retiring the old `data` bucket.
-- All statements are idempotent and leave `wt-media` bucket records untouched.

-- 1. Soft-delete legacy operations_files still pointing to `data` bucket or empty bucket_key
UPDATE operations_files
SET deleted_at = COALESCE(deleted_at, UTC_TIMESTAMP())
WHERE deleted_at IS NULL
  AND (bucket_key = '' OR bucket_key = 'data');

-- 2. Reset legacy materials whose source_object_key is not in `s3://wt-media/...`
UPDATE materials
SET video_status = 'not_downloaded',
    source_object_key = '',
    video_size_bytes = NULL,
    video_sha256 = '',
    updated_at = UTC_TIMESTAMP()
WHERE source_object_key <> ''
  AND source_object_key NOT LIKE 's3://wt-media/%';

-- 3. Archive legacy composite_outputs still referencing non-`wt-media` objects
UPDATE composite_outputs
SET publish_status = 'archived',
    updated_at = UTC_TIMESTAMP()
WHERE object_key <> ''
  AND object_key NOT LIKE 's3://wt-media/%'
  AND publish_status <> 'archived';

-- 4. Cancel pending/failed file_transfer_tasks pointing to non-`wt-media` objects
UPDATE file_transfer_tasks
SET status = 'cancelled',
    updated_at = UTC_TIMESTAMP()
WHERE status IN ('pending', 'failed')
  AND source_object_key <> ''
  AND source_object_key NOT LIKE 's3://wt-media/%';
