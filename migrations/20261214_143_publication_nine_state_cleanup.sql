-- 发布模块（CHG-20261214-001）：收口为 9 态状态机。
-- 1. 先放宽 occupied_output_id 生成列为 status NOT IN ('cancelled', 'abandoned')，
--    避免历史 abandoned（已释放占用且成片已被新任务占用）在归并至 cancelled 时触发 uq_publication_output 冲突；
-- 2. 存量 abandoned 归并至 cancelled（已终止），存量 awaiting_human 结案为 failed（发布失败）并释放孤儿窗口占用；
-- 3. 收口 publication_task.occupied_output_id 为 status <> 'cancelled'，安全终止即自动释放成片硬占用；
-- 4. publication_task.executing_account_uid 与 publication_attempt 活跃生成列移除 awaiting_human。

ALTER TABLE publication_task
    MODIFY COLUMN occupied_output_id BIGINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status NOT IN ('cancelled', 'abandoned') THEN composite_output_id ELSE NULL END) STORED;

UPDATE publication_task
SET status = 'cancelled', updated_at = NOW(6)
WHERE status = 'abandoned';

UPDATE publication_task
SET status = 'failed',
    failure_code = COALESCE(NULLIF(failure_code, ''), 'account_auth_expired'),
    failure_message = COALESCE(NULLIF(failure_message, ''), '请确认账号登录状态后重试'),
    updated_at = NOW(6)
WHERE status = 'awaiting_human';

UPDATE publication_attempt
SET status = 'interrupted',
    stage = 'finished',
    finished_at = COALESCE(finished_at, NOW(6)),
    resolved_at = COALESCE(resolved_at, NOW(6)),
    scene_closed_at = COALESCE(scene_closed_at, NOW(6)),
    automatic_slot = NULL
WHERE status = 'awaiting_human';

UPDATE publication_profile_use p
JOIN publication_attempt a ON a.id = p.attempt_id
SET p.released_at = COALESCE(p.released_at, NOW(6)),
    p.disposition = COALESCE(p.disposition, 'migrated_failed')
WHERE p.released_at IS NULL
  AND a.status = 'interrupted'
  AND a.resolved_at IS NOT NULL;

ALTER TABLE publication_attempt
    MODIFY COLUMN active_profile_id BIGINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status = 'running' OR
          (status = 'interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN browser_profile_id ELSE NULL END) STORED,
    MODIFY COLUMN active_admission_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status = 'running' OR
          (status = 'interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN admission_slot ELSE NULL END) STORED,
    MODIFY COLUMN active_automatic_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status = 'running' OR
          (status = 'interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN automatic_slot ELSE NULL END) STORED;

ALTER TABLE publication_task
    MODIFY COLUMN occupied_output_id BIGINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status <> 'cancelled' THEN composite_output_id ELSE NULL END) STORED,
    MODIFY COLUMN executing_account_uid VARCHAR(255) COLLATE utf8mb4_bin GENERATED ALWAYS AS
      (CASE WHEN status = 'running' THEN platform_account_uid ELSE NULL END) STORED;
