-- 发布管理。仅新增软预占，保留存量候选与正式任务。
-- 旧版重复选片由最早保存的批次预占，其他批次在下次配置时重新选片。
-- 回滚时先回退发布服务，再删除此表；候选配置与任务仍保存在原表中。
CREATE TABLE IF NOT EXISTS publication_batch_reservation (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 batch_id BIGINT UNSIGNED NULL,
 platform VARCHAR(32) NOT NULL,
 composite_output_id BIGINT UNSIGNED NOT NULL,
 row_key VARCHAR(64) COLLATE utf8mb4_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 UNIQUE KEY uq_publication_batch_reservation_output(platform,composite_output_id),
 KEY idx_publication_batch_reservation_batch(batch_id),
 CONSTRAINT fk_publication_batch_reservation_batch FOREIGN KEY(batch_id) REFERENCES publication_batch(id) ON DELETE CASCADE,
 CONSTRAINT fk_publication_batch_reservation_output FOREIGN KEY(composite_output_id) REFERENCES composite_outputs(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

INSERT INTO publication_batch_reservation (batch_id,platform,composite_output_id,row_key,created_at)
SELECT batch_id,platform,output_id,row_key,updated_at
FROM (
 SELECT b.id AS batch_id,b.platform,c.output_id,c.row_key,b.updated_at,
        ROW_NUMBER() OVER(PARTITION BY b.platform,c.output_id ORDER BY b.updated_at,b.id,c.row_key) AS position_no
 FROM publication_batch b
 JOIN JSON_TABLE(b.config_json,'$.candidates[*]' COLUMNS(
  output_id BIGINT UNSIGNED PATH '$.composite_output_id' NULL ON EMPTY NULL ON ERROR,
  row_key VARCHAR(64) PATH '$.row_key' NULL ON EMPTY NULL ON ERROR
 )) c
 JOIN composite_outputs o ON o.id=c.output_id
 LEFT JOIN publication_task t ON t.platform=b.platform AND t.occupied_output_id=o.id
 WHERE b.execution_status='not_started' AND b.started_at IS NULL AND b.stopped_at IS NULL
   AND t.id IS NULL AND c.row_key IS NOT NULL AND c.row_key<>''
) ranked
WHERE position_no=1
ON DUPLICATE KEY UPDATE id=publication_batch_reservation.id;
