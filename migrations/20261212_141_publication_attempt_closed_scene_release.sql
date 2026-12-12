-- 发布模块：自动任务结果待核实但本机已明确关闭现场（scene_closed_at IS NOT NULL）后，
-- 释放同浏览器窗口/并发槽位及账号执行锁，避免平台拒收投稿时永久锁死该账号其余投稿任务。
-- 原任务仍保留 uncertain 状态与 occupied_output_id 占位，防止同一成片重复投稿；
-- 窗口未确认关闭（scene_closed_at IS NULL）时仍由 publication_attempt.active_profile_id 与 publication_profile_use 严格互斥。
ALTER TABLE publication_attempt
    MODIFY COLUMN active_profile_id BIGINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN browser_profile_id ELSE NULL END) STORED,
    MODIFY COLUMN active_admission_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN admission_slot ELSE NULL END) STORED,
    MODIFY COLUMN active_automatic_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND scene_closed_at IS NULL)
        THEN automatic_slot ELSE NULL END) STORED;

ALTER TABLE publication_task
    MODIFY COLUMN executing_account_uid VARCHAR(255) COLLATE utf8mb4_bin GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') THEN platform_account_uid ELSE NULL END) STORED;
