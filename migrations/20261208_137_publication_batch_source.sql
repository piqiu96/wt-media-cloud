-- 发布批次来源。存量批次及旧版写入沿用 manual 默认值。
-- 回滚时先停用复刻编排，保留列供历史查询。确认无需保留来源后方可删除该列与约束。
ALTER TABLE publication_batch
    ADD COLUMN source_type VARCHAR(16) NOT NULL DEFAULT 'manual',
    ADD COLUMN replication_accounts_json JSON NULL,
    ADD CONSTRAINT chk_publication_batch_source CHECK (source_type IN ('manual', 'replication'));
