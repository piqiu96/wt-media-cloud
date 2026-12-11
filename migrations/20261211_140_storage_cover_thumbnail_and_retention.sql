-- CHG-20261211-012: Material cover 320px WebP thumbnails and OSS retention tracking.
-- Image library, video library, user-uploaded files, cover templates, and video-slices
-- are never automatically reclaimed.

ALTER TABLE source_contents
  ADD COLUMN cover_thumbnail_key VARCHAR(255) NOT NULL DEFAULT '' AFTER cover_url,
  ADD COLUMN cover_thumbnail_synced_at DATETIME(6) NULL AFTER cover_thumbnail_key;

ALTER TABLE materials
  ADD COLUMN oss_reclaimed_at DATETIME(6) NULL AFTER video_prepared_at;

ALTER TABLE composite_outputs
  ADD COLUMN video_reclaimed_at DATETIME(6) NULL AFTER updated_at;
