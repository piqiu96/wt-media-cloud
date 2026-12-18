-- 内容生产，不兼容旧 Worker，回滚需恢复迁移前备份。
UPDATE compose_tasks SET error_code='worker_interrupted', error_message='云端执行中断，可重试' WHERE error_code='execution_uncertain';
UPDATE compose_task_attempts SET error_code='worker_interrupted', error_message='云端执行中断，可重试' WHERE error_code='execution_uncertain';
ALTER TABLE compose_task_attempts DROP FOREIGN KEY fk_compose_attempt_review_actor, DROP CHECK chk_compose_attempt_review;
ALTER TABLE compose_task_attempts
  ADD COLUMN logs_json JSON NULL AFTER steps_json,
  DROP COLUMN uncertain_review_actor_id,
  DROP COLUMN uncertain_review_evidence,
  DROP COLUMN uncertain_reviewed_at;
DROP TABLE IF EXISTS storage_content_claims;
