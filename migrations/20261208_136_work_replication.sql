-- 作品复刻控制单与有序明细。回退应用时保留快照、关联事实与操作回执。
CREATE TABLE work_replication_task (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 team_id BIGINT UNSIGNED NOT NULL,
 operator_id BIGINT UNSIGNED NOT NULL,
 category_id BIGINT UNSIGNED NOT NULL,
 name VARCHAR(60) NOT NULL,
 mode VARCHAR(8) NOT NULL,
 source_work_id BIGINT UNSIGNED NULL,
 source_url VARCHAR(2048) NOT NULL DEFAULT '',
 reference_title VARCHAR(2000) NOT NULL DEFAULT '',
 target_platform VARCHAR(32) NOT NULL,
 compose_strategy_id BIGINT UNSIGNED NOT NULL,
 target_count INT UNSIGNED NOT NULL,
 content_preset_json JSON NOT NULL,
 material_id BIGINT UNSIGNED NULL,
 compose_batch_id BIGINT UNSIGNED NULL,
 publication_batch_id BIGINT UNSIGNED NULL,
 publication_batch_revision BIGINT UNSIGNED NULL,
 uploaded_file_id BIGINT NULL,
 status VARCHAR(24) NOT NULL,
 has_exception BOOLEAN NOT NULL DEFAULT FALSE,
 composed_count INT UNSIGNED NOT NULL DEFAULT 0,
 published_count INT UNSIGNED NOT NULL DEFAULT 0,
 revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
 request_key VARBINARY(64) NOT NULL,
 request_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 operation VARCHAR(24) NOT NULL DEFAULT '',
 operation_token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 operation_until DATETIME(6) NULL,
 operation_item_id BIGINT UNSIGNED NULL,
 degraded BOOLEAN NOT NULL DEFAULT FALSE,
 error_message VARCHAR(500) NOT NULL DEFAULT '',
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE KEY uq_replication_request (operator_id,request_key),
 UNIQUE KEY uq_replication_publication_batch (publication_batch_id),
 KEY idx_replication_owner (operator_id,id),
 KEY idx_replication_team (team_id,category_id,id),
 KEY idx_replication_status_scan (status,operation_until,id),
 CONSTRAINT chk_replication_mode CHECK (mode IN ('internal','external')),
 CONSTRAINT chk_replication_target_count CHECK (target_count BETWEEN 1 AND 50),
 CONSTRAINT fk_replication_work FOREIGN KEY (source_work_id) REFERENCES work(id),
 CONSTRAINT fk_replication_batch FOREIGN KEY (publication_batch_id) REFERENCES publication_batch(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE work_replication_item (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 replication_task_id BIGINT UNSIGNED NOT NULL,
 item_order INT UNSIGNED NOT NULL,
 media_account_id BIGINT UNSIGNED NOT NULL,
 platform_account_uid VARBINARY(255) NOT NULL,
 compose_task_id BIGINT UNSIGNED NULL,
 composite_output_id BIGINT UNSIGNED NULL,
 publication_task_id BIGINT UNSIGNED NULL,
 work_id BIGINT UNSIGNED NULL,
 status VARCHAR(24) NOT NULL,
 title VARCHAR(4000) NOT NULL DEFAULT '',
 cover_file_id BIGINT NULL,
 video_url VARCHAR(2048) NOT NULL DEFAULT '',
 error_message VARCHAR(500) NOT NULL DEFAULT '',
 prepared_candidate JSON NULL,
 UNIQUE KEY uq_replication_item_order (replication_task_id,item_order),
 UNIQUE KEY uq_replication_item_account (replication_task_id,media_account_id),
 CONSTRAINT fk_replication_item_task FOREIGN KEY (replication_task_id) REFERENCES work_replication_task(id),
 CONSTRAINT fk_replication_item_work FOREIGN KEY (work_id) REFERENCES work(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE work_replication_request (
 replication_task_id BIGINT UNSIGNED NOT NULL,
 request_key VARBINARY(64) NOT NULL,
 request_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY (replication_task_id,request_key),
 CONSTRAINT fk_replication_request_task FOREIGN KEY (replication_task_id) REFERENCES work_replication_task(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE work_replication_candidate_file (
 replication_item_id BIGINT UNSIGNED NOT NULL,
 file_id BIGINT NOT NULL,
 PRIMARY KEY (replication_item_id,file_id),
 KEY idx_replication_candidate_file (file_id),
 CONSTRAINT fk_replication_candidate_item FOREIGN KEY (replication_item_id) REFERENCES work_replication_item(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
