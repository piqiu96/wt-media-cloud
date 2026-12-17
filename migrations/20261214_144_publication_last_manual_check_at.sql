-- 发布模块（CHG-20261214-001）：新增独立手动核验冷却时间戳，
-- 避免快速 API 核验清空 manual_check_requested_at 后绕过 30 秒重新核验冷却。

ALTER TABLE publication_task
    ADD COLUMN last_manual_check_at DATETIME(6) NULL AFTER manual_check_requested_at;

UPDATE publication_task
SET last_manual_check_at = manual_check_requested_at
WHERE manual_check_requested_at IS NOT NULL;
