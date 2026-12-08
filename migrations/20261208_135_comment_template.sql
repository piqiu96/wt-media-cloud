-- 互动管理：新增独立模板表，兼容旧版 Cloud。回滚应用时保留模板数据。
CREATE TABLE comment_template (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    team_id BIGINT UNSIGNED NOT NULL,
    scope VARCHAR(16) COLLATE utf8mb4_bin NOT NULL,
    owner_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    category_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    template_type VARCHAR(16) COLLATE utf8mb4_bin NOT NULL,
    title VARCHAR(128) NOT NULL,
    content TEXT NOT NULL,
    enabled TINYINT(1) NOT NULL DEFAULT 1,
    revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    PRIMARY KEY (id),
    KEY idx_comment_template_scope (team_id, scope, owner_id, category_id, enabled),
    CONSTRAINT fk_comment_template_team FOREIGN KEY (team_id) REFERENCES operation_teams(id),
    CONSTRAINT chk_comment_template_scope CHECK ((scope = 'team' AND owner_id = 0) OR (scope = 'personal' AND owner_id > 0)),
    CONSTRAINT chk_comment_template_type CHECK (template_type IN ('reply', 'first_comment'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
