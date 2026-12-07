-- 发布管理。已有任务默认 NULL，保留原有领取与公开核验行为。
-- 回滚时先停止预约写入，处理已受理预约，保留预约与稿件事实后再恢复原约束并删除索引、字段。
ALTER TABLE publication_task
 DROP CHECK chk_publication_status,
 ADD COLUMN scheduled_publish_at DATETIME(6) NULL,
 ADD KEY idx_publication_scheduled_due(status, scheduled_publish_at),
 ADD CONSTRAINT chk_publication_scheduled_status CHECK (
   status IN ('pending','queued','running','awaiting_human','uncertain','reviewing','scheduled','failed','published','cancelled','abandoned')
   AND (status <> 'scheduled' OR scheduled_publish_at IS NOT NULL)
 );
