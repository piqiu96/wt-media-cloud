-- 代理管理：新增用途字段 usage_type，区分账号专用代理（profile_bound）与匿名采集池代理（anonymous_pool）。
-- 向后兼容：新增列默认值为 profile_bound，存量代理均自动保持账号专用语义；回滚应用时保留列与数据。
ALTER TABLE proxies
    ADD COLUMN usage_type VARCHAR(32) COLLATE utf8mb4_bin NOT NULL DEFAULT 'profile_bound' AFTER source;

CREATE INDEX idx_proxies_team_usage_enabled ON proxies (team_id, usage_type, enabled);
