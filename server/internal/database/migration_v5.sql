CREATE TABLE download_task_v5 (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_url TEXT NOT NULL CHECK (length(source_url) BETWEEN 1 AND 4096),
  task_type TEXT NOT NULL CHECK (task_type IN ('download', 'forward', 'video', 'chat_export')),
  source_mode TEXT NOT NULL DEFAULT 'messages'
    CHECK (source_mode IN ('messages', 'chat')),
  detect_grouped_media INTEGER NOT NULL DEFAULT 0
    CHECK (detect_grouped_media IN (0, 1)),
  range_type TEXT NOT NULL DEFAULT ''
    CHECK (range_type IN ('', 'time', 'message_id')),
  range_start INTEGER NOT NULL DEFAULT 0 CHECK (range_start >= 0),
  range_end INTEGER NOT NULL DEFAULT 0 CHECK (range_end >= 0),
  include_discussion INTEGER NOT NULL DEFAULT 0
    CHECK (include_discussion IN (0, 1)),
  target_url TEXT NOT NULL DEFAULT '' CHECK (length(target_url) <= 4096),
  forward_silent INTEGER NOT NULL DEFAULT 0 CHECK (forward_silent IN (0, 1)),
  forward_drop_author INTEGER NOT NULL DEFAULT 0 CHECK (forward_drop_author IN (0, 1)),
  forward_drop_media_captions INTEGER NOT NULL DEFAULT 0
    CHECK (forward_drop_media_captions IN (0, 1)),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
  progress INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
  bytes_downloaded INTEGER NOT NULL DEFAULT 0 CHECK (bytes_downloaded >= 0),
  total_bytes INTEGER NOT NULL DEFAULT 0 CHECK (total_bytes >= 0),
  download_speed_bytes INTEGER NOT NULL DEFAULT 0 CHECK (download_speed_bytes >= 0),
  output_path TEXT NOT NULL DEFAULT '' CHECK (length(output_path) <= 4096),
  error_message TEXT NOT NULL DEFAULT '' CHECK (length(error_message) <= 2000),
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CHECK (
    task_type != 'forward' OR
    (source_mode = 'messages' AND length(target_url) >= 1 AND range_type = '' AND
      range_start = 0 AND range_end = 0 AND include_discussion = 0)
  ),
  CHECK (
    task_type = 'forward' OR
    (target_url = '' AND forward_silent = 0 AND forward_drop_author = 0 AND
      forward_drop_media_captions = 0)
  )
);

CREATE TABLE task_log_v5 (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id INTEGER NOT NULL REFERENCES download_task_v5(id) ON DELETE CASCADE,
  level TEXT NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
  message TEXT NOT NULL CHECK (length(message) BETWEEN 1 AND 4000),
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO download_task_v5 (
  id, source_url, task_type, source_mode, detect_grouped_media,
  range_type, range_start, range_end, include_discussion,
  status, progress, bytes_downloaded, total_bytes, download_speed_bytes,
  output_path, error_message, created_at, updated_at
)
SELECT
  id, source_url, task_type, source_mode, detect_grouped_media,
  range_type, range_start, range_end, include_discussion,
  status, progress, bytes_downloaded, total_bytes, download_speed_bytes,
  output_path, error_message, created_at, updated_at
FROM download_task;

INSERT INTO task_log_v5 (id, task_id, level, message, created_at)
SELECT id, task_id, level, message, created_at FROM task_log;

DROP TABLE task_log;
DROP TABLE download_task;

ALTER TABLE download_task_v5 RENAME TO download_task;
ALTER TABLE task_log_v5 RENAME TO task_log;

CREATE INDEX idx_download_task_status_id ON download_task (status, id);
CREATE INDEX idx_download_task_created_at ON download_task (created_at DESC, id DESC);
CREATE INDEX idx_task_log_task_id_id ON task_log (task_id, id);
