-- Work: additive projections and multi-platform collection. Apply before updating Cloud.
-- Roll back Cloud first and retain these columns and nullable snapshots to preserve collected data.
ALTER TABLE work
 ADD COLUMN platform_submission_id VARCHAR(255) COLLATE utf8mb4_bin NOT NULL DEFAULT '',
 ADD COLUMN work_status VARCHAR(24) NOT NULL DEFAULT 'normal',
 ADD COLUMN tags_json JSON NOT NULL DEFAULT (JSON_ARRAY()),
 ADD COLUMN comment_count INT UNSIGNED NOT NULL DEFAULT 0,
 ADD COLUMN unread_comment_count INT UNSIGNED NOT NULL DEFAULT 0,
 ADD COLUMN has_pinned_comment TINYINT(1) NOT NULL DEFAULT 0,
 ADD COLUMN pinned_comment_summary VARCHAR(300) NOT NULL DEFAULT '',
 ADD KEY idx_work_status_published (work_status, published_at, id),
 ADD KEY idx_work_tags ((CAST(tags_json->'$[*].tag' AS CHAR(24) ARRAY)));

UPDATE work w JOIN publication_task p
 ON p.id = w.publication_id AND p.work_id = w.id AND p.current_attempt_id = w.attempt_id
 AND p.platform = w.platform AND p.platform_work_id = w.platform_work_id
 AND p.operator_id = w.operator_id AND p.team_id = w.team_id AND p.category_id = w.category_id
 AND p.media_account_id = w.media_account_id AND p.platform_account_uid = w.platform_account_uid
 SET w.platform_submission_id = p.platform_submission_id
 WHERE w.platform = 'baidu' AND p.status = 'published' AND p.platform_submission_id REGEXP '^[1-9][0-9]*$';

ALTER TABLE work_metric
 ADD COLUMN delta_view_1h BIGINT UNSIGNED NULL,
 ADD COLUMN delta_view_6h BIGINT UNSIGNED NULL,
 ADD COLUMN delta_view_24h BIGINT UNSIGNED NULL,
 ADD COLUMN auto_collect_stopped TINYINT(1) NOT NULL DEFAULT 0,
 ADD KEY idx_work_metric_view (view DESC, work_id),
 ADD KEY idx_work_metric_like (`like` DESC, work_id),
 ADD KEY idx_work_metric_delta_24h (delta_view_24h DESC, work_id);

ALTER TABLE work_metric_snapshot
 MODIFY COLUMN `like` BIGINT UNSIGNED NULL,
 MODIFY COLUMN favorite BIGINT UNSIGNED NULL,
 MODIFY COLUMN coin BIGINT UNSIGNED NULL,
 MODIFY COLUMN reply BIGINT UNSIGNED NULL,
 MODIFY COLUMN danmaku BIGINT UNSIGNED NULL;

INSERT INTO work_metric (work_id, status, source, next_attempt_at)
 SELECT id, 'queued', IF(platform = 'baidu', 'baidu_creator_backend', 'bilibili_public_api'), first_observed_at
 FROM work WHERE platform IN ('bilibili', 'baidu')
 ON DUPLICATE KEY UPDATE work_metric.work_id = work_metric.work_id;
