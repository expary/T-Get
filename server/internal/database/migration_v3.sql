ALTER TABLE download_task
ADD COLUMN detect_grouped_media INTEGER NOT NULL DEFAULT 0
CHECK (detect_grouped_media IN (0, 1));
