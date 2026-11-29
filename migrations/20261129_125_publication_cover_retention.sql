ALTER TABLE operations_files
    ADD COLUMN original_removal_pending BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN reclaimed_object_key VARCHAR(1024) NULL;
