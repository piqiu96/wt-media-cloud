-- 互动管理：评论模板新增可选平台筛选字段，互动任务及明细新增动作步默认间隔字段。
-- 向后兼容：新增列均有默认值，旧版应用可忽略新列；回滚应用时保留列与数据。
ALTER TABLE comment_template
    ADD COLUMN platform VARCHAR(32) COLLATE utf8mb4_bin NOT NULL DEFAULT '' AFTER category_id;

ALTER TABLE interaction_task
    ADD COLUMN step_interval_seconds INT UNSIGNED NOT NULL DEFAULT 3 AFTER interval_seconds;

ALTER TABLE interaction_task_item
    ADD COLUMN step_interval_seconds INT UNSIGNED NULL AFTER actions_json;
