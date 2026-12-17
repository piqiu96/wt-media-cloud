-- Module: work, interaction, publish
-- Purpose:
--   1. Drop per-work comment_sync table (replaced by account-level account_sync_state).
--   2. Add account_sync_state table (PK: media_account_id, sync_kind) for unified metrics/comments sync state, cooldowns, batch fallback work_ids, and risk-control circuit breaker pause.
--   3. Add work.last_commented_at + index for work-aggregated comments listing and backfill from work_comment.
-- Compatibility: forward-only schema cleanup; rollback requires recreating comment_sync and dropping account_sync_state / work.last_commented_at.

DROP TABLE IF EXISTS comment_sync;

CREATE TABLE IF NOT EXISTS account_sync_state (
    media_account_id BIGINT UNSIGNED NOT NULL,
    sync_kind VARCHAR(16) NOT NULL,
    operator_id BIGINT NOT NULL,
    team_id BIGINT NOT NULL,
    platform VARCHAR(32) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'idle',
    last_synced_at DATETIME(6) NULL,
    next_due_at DATETIME(6) NULL,
    requested_work_ids_json JSON NULL,
    lease_token CHAR(64) NULL,
    lease_until DATETIME(6) NULL,
    failures INT UNSIGNED NOT NULL DEFAULT 0,
    last_error_code VARCHAR(64) NULL,
    last_error_message VARCHAR(255) NULL,
    paused_reason VARCHAR(64) NULL,
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (media_account_id, sync_kind),
    KEY idx_account_sync_claim (operator_id, sync_kind, status, next_due_at),
    KEY idx_account_sync_operator_status (operator_id, sync_kind, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE work
    ADD COLUMN last_commented_at DATETIME(6) NULL AFTER pinned_comment_summary,
    ADD INDEX idx_work_comment_agg (operator_id, team_id, last_commented_at, id);

UPDATE work w
    JOIN (
        SELECT work_id, MAX(commented_at) AS max_at
        FROM work_comment
        WHERE is_deleted = 0
        GROUP BY work_id
    ) c ON c.work_id = w.id
SET w.last_commented_at = c.max_at;
