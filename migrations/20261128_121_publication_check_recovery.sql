ALTER TABLE publication_task
 ADD COLUMN check_retry_available BOOLEAN NOT NULL DEFAULT FALSE,
 ADD COLUMN manual_check_requested_at DATETIME(6) NULL;

UPDATE publication_task
SET check_retry_available=TRUE
WHERE status='reviewing' AND last_checked_at=check_stopped_at
  AND accepted_at>UTC_TIMESTAMP(6) - INTERVAL 24 HOUR
  AND current_attempt_id IS NOT NULL AND platform_submission_id<>'';
