ALTER TABLE publication_attempt
    ADD COLUMN scene_closed_at DATETIME(6) NULL;

ALTER TABLE publication_profile_use
    ADD COLUMN check_window_limit SMALLINT UNSIGNED NOT NULL DEFAULT 0,
    DROP CHECK chk_publication_profile_use_identity,
    MODIFY COLUMN active_main_id VARBINARY(1020) GENERATED ALWAYS AS (IF(released_at IS NULL AND window_slot>0,bit_main_user_id,NULL)) STORED,
    MODIFY COLUMN active_profile_id VARBINARY(1020) GENERATED ALWAYS AS (IF(released_at IS NULL AND window_slot>0,bit_profile_id,NULL)) STORED,
    MODIFY COLUMN active_window_slot SMALLINT UNSIGNED GENERATED ALWAYS AS (IF(released_at IS NULL AND window_slot>0,window_slot,NULL)) STORED,
    ADD CONSTRAINT chk_publication_profile_use_identity CHECK (
        OCTET_LENGTH(bit_main_user_id)>0 AND OCTET_LENGTH(bit_profile_id)>0
        AND (window_slot>0 OR (kind='check' AND check_window_limit>0))
    );
