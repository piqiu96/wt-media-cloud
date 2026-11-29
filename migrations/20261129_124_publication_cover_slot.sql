ALTER TABLE operations_files
    ADD COLUMN publication_cover_slot CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL,
    ADD UNIQUE KEY uq_operations_files_cover_slot (publication_cover_slot);

CREATE TABLE operations_file_replaced_objects (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    file_id BIGINT NOT NULL,
    location VARCHAR(2048) NOT NULL,
    created_at DATETIME(6) NOT NULL
);
