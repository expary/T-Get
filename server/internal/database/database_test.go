package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenInitializesSchemaV5(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	assertVersionAndTables(t, db)
	if _, err := db.ExecContext(t.Context(),
		"INSERT INTO download_task (source_url, task_type) VALUES (?, ?)",
		"https://t.me/example/1", "unsupported",
	); err == nil {
		t.Fatal("invalid task type was accepted")
	}
	if _, err := db.ExecContext(t.Context(),
		"INSERT INTO download_task (source_url, task_type) VALUES (?, ?)",
		"https://t.me/example/1", "download",
	); err != nil {
		t.Fatalf("insert download task: %v", err)
	}
	var detectGroupedMedia, includeDiscussion, silent, dropAuthor, dropMediaCaptions int
	var mode, rangeType, targetURL string
	var rangeStart, rangeEnd int64
	if err := db.QueryRowContext(t.Context(), `
			SELECT detect_grouped_media, source_mode, range_type, range_start, range_end,
				include_discussion, target_url, forward_silent, forward_drop_author,
				forward_drop_media_captions
			FROM download_task
			WHERE source_url = 'https://t.me/example/1'
		`).Scan(&detectGroupedMedia, &mode, &rangeType, &rangeStart, &rangeEnd,
		&includeDiscussion, &targetURL, &silent, &dropAuthor, &dropMediaCaptions); err != nil {
		t.Fatalf("read task defaults: %v", err)
	}
	if detectGroupedMedia != 0 || mode != "messages" || rangeType != "" || rangeStart != 0 || rangeEnd != 0 || includeDiscussion != 0 || targetURL != "" || silent != 0 || dropAuthor != 0 || dropMediaCaptions != 0 {
		t.Fatalf("unexpected task defaults: grouped=%d mode=%q range=(%q,%d,%d) discussion=%d target=%q flags=(%d,%d,%d)", detectGroupedMedia, mode, rangeType, rangeStart, rangeEnd, includeDiscussion, targetURL, silent, dropAuthor, dropMediaCaptions)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO download_task (source_url, task_type)
		VALUES ('https://t.me/example/2', 'forward')
	`); err == nil {
		t.Fatal("forward task without target was accepted")
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO download_task (
			source_url, task_type, target_url, forward_silent,
			forward_drop_author, forward_drop_media_captions
		) VALUES ('https://t.me/example/2', 'forward', 'https://t.me/target', 1, 0, 1)
	`); err != nil {
		t.Fatalf("insert forward task with independent flags: %v", err)
	}
}

func TestOpenMigratesSchemaV4WithoutChangingHistoricalTasksOrLogs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open v2 database: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), initialSchema); err != nil {
		t.Fatalf("create v1 schema: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), migrationV2); err != nil {
		t.Fatalf("create v2 schema: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), migrationV3); err != nil {
		t.Fatalf("create v3 schema: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), migrationV4); err != nil {
		t.Fatalf("create v4 schema: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 4"); err != nil {
		t.Fatalf("set v4 schema version: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
			INSERT INTO download_task (
				id, source_url, task_type, source_mode, detect_grouped_media,
				range_type, range_start, range_end, include_discussion,
				status, progress, bytes_downloaded, total_bytes, download_speed_bytes,
				output_path, error_message, created_at, updated_at
			) VALUES (
				7, 'https://t.me/example/1', 'video', 'messages', 1,
				'', 0, 0, 0, 'succeeded', 100, 12, 12, 0,
				'/tmp/video.mp4', '', '2026-07-01 01:02:03', '2026-07-01 02:03:04'
			)
		`); err != nil {
		t.Fatalf("seed historical task: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO task_log (id, task_id, level, message, created_at)
		VALUES (9, 7, 'info', '历史日志', '2026-07-01 02:03:04')
	`); err != nil {
		t.Fatalf("seed historical log: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close v2 database: %v", err)
	}

	db, err = Open(path)
	if err != nil {
		t.Fatalf("migrate v2 database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	assertVersionAndTables(t, db)

	var sourceURL, taskType, mode, rangeType, targetURL, status, outputPath, createdAt, updatedAt string
	var detectGroupedMedia, includeDiscussion, silent, dropAuthor, dropMediaCaptions, progress int
	var rangeStart, rangeEnd int64
	if err := db.QueryRowContext(t.Context(), `
			SELECT source_url, task_type, detect_grouped_media, source_mode, range_type,
				range_start, range_end, include_discussion, target_url, forward_silent,
				forward_drop_author, forward_drop_media_captions, status, progress,
				output_path, created_at, updated_at
			FROM download_task WHERE id = 7
		`).Scan(&sourceURL, &taskType, &detectGroupedMedia, &mode, &rangeType,
		&rangeStart, &rangeEnd, &includeDiscussion, &targetURL, &silent,
		&dropAuthor, &dropMediaCaptions, &status, &progress, &outputPath, &createdAt, &updatedAt); err != nil {
		t.Fatalf("read migrated task: %v", err)
	}
	if sourceURL != "https://t.me/example/1" || taskType != "video" || detectGroupedMedia != 1 || mode != "messages" || rangeType != "" || rangeStart != 0 || rangeEnd != 0 || includeDiscussion != 0 || targetURL != "" || silent != 0 || dropAuthor != 0 || dropMediaCaptions != 0 || status != "succeeded" || progress != 100 || outputPath != "/tmp/video.mp4" || createdAt != "2026-07-01 01:02:03" || updatedAt != "2026-07-01 02:03:04" {
		t.Fatalf("migrated task changed: source=%q type=%q grouped=%d mode=%q range=(%q,%d,%d) discussion=%d target=%q flags=(%d,%d,%d) status=%q progress=%d output=%q created=%q updated=%q", sourceURL, taskType, detectGroupedMedia, mode, rangeType, rangeStart, rangeEnd, includeDiscussion, targetURL, silent, dropAuthor, dropMediaCaptions, status, progress, outputPath, createdAt, updatedAt)
	}
	var logTaskID int64
	var logLevel, logMessage, logCreatedAt string
	if err := db.QueryRowContext(t.Context(), `
		SELECT task_id, level, message, created_at FROM task_log WHERE id = 9
	`).Scan(&logTaskID, &logLevel, &logMessage, &logCreatedAt); err != nil {
		t.Fatalf("read migrated log: %v", err)
	}
	if logTaskID != 7 || logLevel != "info" || logMessage != "历史日志" || logCreatedAt != "2026-07-01 02:03:04" {
		t.Fatalf("migrated log changed: task=%d level=%q message=%q created=%q", logTaskID, logLevel, logMessage, logCreatedAt)
	}
	var foreignKeyViolation string
	if err := db.QueryRowContext(t.Context(), "SELECT COALESCE((SELECT \"table\" FROM pragma_foreign_key_check LIMIT 1), '')").Scan(&foreignKeyViolation); err != nil {
		t.Fatalf("check migrated foreign keys: %v", err)
	}
	if foreignKeyViolation != "" {
		t.Fatalf("foreign key violation in table %q", foreignKeyViolation)
	}
	result, err := db.ExecContext(t.Context(), `
		INSERT INTO download_task (source_url, task_type) VALUES ('https://t.me/example/2', 'download')
	`)
	if err != nil {
		t.Fatalf("insert task after migration: %v", err)
	}
	id, err := result.LastInsertId()
	if err != nil || id <= 7 {
		t.Fatalf("new task id = %d, error = %v", id, err)
	}
}

func TestOpenMigratesSchemaV1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open v1 database: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), initialSchema); err != nil {
		t.Fatalf("create v1 schema: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 1"); err != nil {
		t.Fatalf("set v1 schema version: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO sys_user (username, password_hash, display_name)
		VALUES ('admin', 'hash', 'Admin')
	`); err != nil {
		t.Fatalf("seed v1 database: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close v1 database: %v", err)
	}

	db, err = Open(path)
	if err != nil {
		t.Fatalf("migrate v1 database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	assertVersionAndTables(t, db)

	var username string
	if err := db.QueryRowContext(t.Context(), "SELECT username FROM sys_user WHERE id = 1").Scan(&username); err != nil {
		t.Fatalf("read migrated user: %v", err)
	}
	if username != "admin" {
		t.Fatalf("username = %q, want admin", username)
	}
}

func assertVersionAndTables(t *testing.T, db *sql.DB) {
	t.Helper()
	var version int
	if err := db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("schema version = %d, want %d", version, schemaVersion)
	}
	for _, table := range []string{"sys_user", "download_task", "task_log", "app_setting"} {
		var count int
		if err := db.QueryRowContext(t.Context(),
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table,
		).Scan(&count); err != nil {
			t.Fatalf("find table %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("table %s count = %d, want 1", table, count)
		}
	}
}
