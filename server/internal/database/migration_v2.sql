CREATE TABLE download_task (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  source_url TEXT NOT NULL CHECK (length(source_url) BETWEEN 1 AND 4096),
  task_type TEXT NOT NULL CHECK (task_type IN ('video', 'chat_export')),
  status TEXT NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
  progress INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
  bytes_downloaded INTEGER NOT NULL DEFAULT 0 CHECK (bytes_downloaded >= 0),
  total_bytes INTEGER NOT NULL DEFAULT 0 CHECK (total_bytes >= 0),
  download_speed_bytes INTEGER NOT NULL DEFAULT 0 CHECK (download_speed_bytes >= 0),
  output_path TEXT NOT NULL DEFAULT '' CHECK (length(output_path) <= 4096),
  error_message TEXT NOT NULL DEFAULT '' CHECK (length(error_message) <= 2000),
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_download_task_status_id ON download_task (status, id);
CREATE INDEX idx_download_task_created_at ON download_task (created_at DESC, id DESC);

CREATE TABLE task_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  task_id INTEGER NOT NULL REFERENCES download_task(id) ON DELETE CASCADE,
  level TEXT NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
  message TEXT NOT NULL CHECK (length(message) BETWEEN 1 AND 4000),
  created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_task_log_task_id_id ON task_log (task_id, id);

CREATE TABLE app_setting (
  setting_key TEXT PRIMARY KEY CHECK (length(setting_key) BETWEEN 1 AND 100),
  setting_value TEXT NOT NULL CHECK (length(setting_value) <= 8192),
  updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);
