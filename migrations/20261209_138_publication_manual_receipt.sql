-- 独立记录人工投稿回执，保留交接结果原文与哈希以支持旧 Agent 重放。
-- 回滚前下线回执消费方，保留人工回执审计备份后再删除列。
ALTER TABLE publication_attempt ADD COLUMN manual_receipt_json JSON NULL;
