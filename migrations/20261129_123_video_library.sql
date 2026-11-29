CREATE TABLE video_asset (
    file_id BIGINT NOT NULL PRIMARY KEY,
    created_at DATETIME(6) NOT NULL,
    CONSTRAINT fk_video_asset_file FOREIGN KEY (file_id) REFERENCES operations_files(id)
);
