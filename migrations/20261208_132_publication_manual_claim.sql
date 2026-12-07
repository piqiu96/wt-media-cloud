-- 发布模块。旧尝试保留 NULL，旧执行快照继续使用默认自动提交语义。
-- 回滚前须结算所有手动尝试，停止新接口后恢复 109/117 的生成列表达式，再移除该列。
ALTER TABLE publication_attempt
    ADD COLUMN manual_claim_revision BIGINT UNSIGNED NULL,
    MODIFY COLUMN active_profile_id BIGINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND (manual_claim_revision IS NULL OR scene_closed_at IS NULL))
        THEN browser_profile_id ELSE NULL END) STORED,
    MODIFY COLUMN active_admission_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND (manual_claim_revision IS NULL OR scene_closed_at IS NULL))
        THEN admission_slot ELSE NULL END) STORED,
    MODIFY COLUMN active_automatic_slot SMALLINT UNSIGNED GENERATED ALWAYS AS
      (CASE WHEN status IN ('running','awaiting_human') OR
          (status='interrupted' AND resolved_at IS NULL AND (manual_claim_revision IS NULL OR scene_closed_at IS NULL))
        THEN automatic_slot ELSE NULL END) STORED;
