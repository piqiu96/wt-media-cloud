-- 互动模块依赖作品投影。应用回退时保留互动任务、快照和占用记录供对账。
ALTER TABLE publication_profile_use
 ADD COLUMN interaction_opened_at DATETIME(6) NULL,
 DROP CHECK chk_publication_profile_use_subject,
 ADD CONSTRAINT chk_publication_profile_use_subject CHECK (kind IN ('publish','check','interaction','comment_sync'));

CREATE TABLE work_comment (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 team_id BIGINT UNSIGNED NOT NULL,
 operator_id BIGINT UNSIGNED NOT NULL,
 work_id BIGINT UNSIGNED NOT NULL,
 media_account_id BIGINT UNSIGNED NOT NULL,
 platform VARCHAR(32) NOT NULL,
 platform_comment_id VARBINARY(255) NOT NULL,
 author_name VARCHAR(255) NOT NULL,
 content TEXT NOT NULL,
 commented_at DATETIME(6) NOT NULL,
 reply_status VARCHAR(16) NOT NULL DEFAULT 'unreplied',
 is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
 is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
 extra_json JSON NULL,
 synced_at DATETIME(6) NOT NULL,
 created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
 UNIQUE KEY uq_work_comment_platform (platform,platform_comment_id),
 KEY idx_work_comment_preview (work_id,is_deleted,is_pinned DESC,commented_at DESC,id DESC),
 KEY idx_work_comment_team (team_id,reply_status,commented_at DESC,id DESC),
 CONSTRAINT fk_work_comment_work FOREIGN KEY (work_id) REFERENCES work(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE interaction_task (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 team_id BIGINT UNSIGNED NOT NULL,
 operator_id BIGINT UNSIGNED NOT NULL,
 platform VARCHAR(32) NOT NULL,
 name VARCHAR(160) NOT NULL,
 interval_seconds INT UNSIGNED NOT NULL DEFAULT 10,
 total_count INT UNSIGNED NOT NULL,
 completed_count INT UNSIGNED NOT NULL DEFAULT 0,
 failed_count INT UNSIGNED NOT NULL DEFAULT 0,
 status VARCHAR(24) NOT NULL,
 request_key VARBINARY(64) NOT NULL,
 request_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
 started_at DATETIME(6) NULL,
 finished_at DATETIME(6) NULL,
 created_at DATETIME(6) NOT NULL,
 updated_at DATETIME(6) NOT NULL,
 UNIQUE KEY uq_interaction_request (operator_id,request_key),
 KEY idx_interaction_owner (operator_id,status,id),
 KEY idx_interaction_team (team_id,id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE interaction_task_item (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
 task_id BIGINT UNSIGNED NOT NULL,
 item_order INT UNSIGNED NOT NULL,
 work_id BIGINT UNSIGNED NOT NULL,
 target_comment_id BIGINT UNSIGNED NULL,
 media_account_id BIGINT UNSIGNED NOT NULL,
 platform_account_uid VARBINARY(255) NOT NULL,
 actions_json JSON NOT NULL,
 step_results_json JSON NOT NULL,
 status VARCHAR(24) NOT NULL,
 attempt_count INT UNSIGNED NOT NULL DEFAULT 0,
 failure_code VARCHAR(64) NOT NULL DEFAULT '',
 failure_message VARCHAR(500) NOT NULL DEFAULT '',
 profile_use_id BIGINT UNSIGNED NULL,
 agent_session_id VARBINARY(128) NULL,
 lease_token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 report_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 successor_item_id BIGINT UNSIGNED NULL,
 not_before DATETIME(6) NULL,
 finished_at DATETIME(6) NULL,
 UNIQUE KEY uq_interaction_item_order (task_id,item_order),
 KEY idx_interaction_item_work (work_id,status),
 CONSTRAINT fk_interaction_item_task FOREIGN KEY (task_id) REFERENCES interaction_task(id),
 CONSTRAINT fk_interaction_item_work FOREIGN KEY (work_id) REFERENCES work(id),
 CONSTRAINT fk_interaction_item_use FOREIGN KEY (profile_use_id) REFERENCES publication_profile_use(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 锁持续至可信关窗，不因超时把可能仍开启的窗口重新派给另一任务。
CREATE TABLE comment_sync (
 work_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
 due_at DATETIME(6) NOT NULL,
 requested_at DATETIME(6) NULL,
 last_synced_at DATETIME(6) NULL,
 agent_session_id VARBINARY(128) NULL,
 lease_token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 profile_use_id BIGINT UNSIGNED NULL,
 report_hash CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 failures INT UNSIGNED NOT NULL DEFAULT 0,
 KEY idx_comment_sync_due (due_at,work_id),
 CONSTRAINT fk_comment_sync_work FOREIGN KEY (work_id) REFERENCES work(id),
 CONSTRAINT fk_comment_sync_use FOREIGN KEY (profile_use_id) REFERENCES publication_profile_use(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE interaction_claim_request (
 owner_id BIGINT UNSIGNED NOT NULL,
 kind VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 request_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
 session_id VARBINARY(128) NOT NULL,
 subject_id BIGINT UNSIGNED NULL,
 lease_token CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
 cancelled BOOLEAN NOT NULL DEFAULT FALSE,
 created_at DATETIME(6) NOT NULL,
 PRIMARY KEY (owner_id,kind,request_key),
 KEY idx_interaction_claim_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
