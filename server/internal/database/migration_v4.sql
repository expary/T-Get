ALTER TABLE download_task
ADD COLUMN source_mode TEXT NOT NULL DEFAULT 'messages'
CHECK (source_mode IN ('messages', 'chat'));

ALTER TABLE download_task
ADD COLUMN range_type TEXT NOT NULL DEFAULT ''
CHECK (range_type IN ('', 'time', 'message_id'));

ALTER TABLE download_task
ADD COLUMN range_start INTEGER NOT NULL DEFAULT 0
CHECK (range_start >= 0);

ALTER TABLE download_task
ADD COLUMN range_end INTEGER NOT NULL DEFAULT 0
CHECK (range_end >= 0);

ALTER TABLE download_task
ADD COLUMN include_discussion INTEGER NOT NULL DEFAULT 0
CHECK (include_discussion IN (0, 1));
