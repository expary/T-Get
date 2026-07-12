package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenInitializesSchemaV4(t *testing.T) {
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
		"https://t.me/example/1", "video",
	); err != nil {
		t.Fatalf("insert task with grouped media default: %v", err)
	}
	var detectGroupedMedia, includeDiscussion int
	var mode, rangeType string
	var rangeStart, rangeEnd int64
	if err := db.QueryRowContext(t.Context(), `
		SELECT detect_grouped_media, source_mode, range_type, range_start, range_end, include_discussion
		FROM download_task
		WHERE source_url = 'https://t.me/example/1'
	`).Scan(&detectGroupedMedia, &mode, &rangeType, &rangeStart, &rangeEnd, &includeDiscussion); err != nil {
		t.Fatalf("read grouped media default: %v", err)
	}
	if detectGroupedMedia != 0 || mode != "messages" || rangeType != "" || rangeStart != 0 || rangeEnd != 0 || includeDiscussion != 0 {
		t.Fatalf("unexpected task defaults: grouped=%d mode=%q range=(%q,%d,%d) discussion=%d", detectGroupedMedia, mode, rangeType, rangeStart, rangeEnd, includeDiscussion)
	}
}

func TestOpenMigratesSchemaV3WithoutChangingHistoricalTasks(t *testing.T) {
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
	if _, err := db.ExecContext(t.Context(), "PRAGMA user_version = 3"); err != nil {
		t.Fatalf("set v3 schema version: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO download_task (source_url, task_type)
		VALUES ('https://t.me/example', 'chat_export')
	`); err != nil {
		t.Fatalf("seed historical task: %v", err)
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

	var taskType, mode, rangeType string
	var detectGroupedMedia, includeDiscussion int
	var rangeStart, rangeEnd int64
	if err := db.QueryRowContext(t.Context(), `
		SELECT task_type, detect_grouped_media, source_mode, range_type,
			range_start, range_end, include_discussion
		FROM download_task WHERE id = 1
	`).Scan(&taskType, &detectGroupedMedia, &mode, &rangeType, &rangeStart, &rangeEnd, &includeDiscussion); err != nil {
		t.Fatalf("read migrated task: %v", err)
	}
	if taskType != "chat_export" || detectGroupedMedia != 0 || mode != "messages" || rangeType != "" || rangeStart != 0 || rangeEnd != 0 || includeDiscussion != 0 {
		t.Fatalf("migrated task = type=%q grouped=%d mode=%q range=(%q,%d,%d) discussion=%d", taskType, detectGroupedMedia, mode, rangeType, rangeStart, rangeEnd, includeDiscussion)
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
