package task

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const taskColumns = `
	id, source_url, task_type, source_mode, detect_grouped_media,
	range_type, range_start, range_end, include_discussion,
	target_url, forward_silent, forward_drop_author, forward_drop_media_captions,
	status, progress, bytes_downloaded, total_bytes,
	download_speed_bytes, output_path, error_message,
	CAST(strftime('%s', created_at) AS INTEGER),
	CAST(strftime('%s', updated_at) AS INTEGER)`

const logColumns = `
	id, task_id, level, message, CAST(strftime('%s', created_at) AS INTEGER)`

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) createMany(ctx context.Context, inputs []CreateInput) ([]Task, []TaskLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("begin task creation: %w", err)
	}
	defer tx.Rollback()

	tasks := make([]Task, 0, len(inputs))
	logs := make([]TaskLog, 0, len(inputs))
	for _, input := range inputs {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO download_task (
				source_url, task_type, source_mode, detect_grouped_media,
				range_type, range_start, range_end, include_discussion,
				target_url, forward_silent, forward_drop_author, forward_drop_media_captions
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, input.SourceURL, input.Type, input.Mode, input.DetectGroupedMedia,
			input.RangeType, input.RangeStart, input.RangeEnd, input.IncludeDiscussion,
			input.TargetURL, input.ForwardSilent, input.ForwardDropAuthor, input.ForwardDropMediaCaptions)
		if err != nil {
			return nil, nil, fmt.Errorf("create task: %w", err)
		}
		id, err := result.LastInsertId()
		if err != nil {
			return nil, nil, fmt.Errorf("read created task id: %w", err)
		}
		log, err := appendLog(ctx, tx, id, LogInfo, "任务已创建")
		if err != nil {
			return nil, nil, err
		}
		current, err := getTask(ctx, tx, id)
		if err != nil {
			return nil, nil, err
		}
		tasks = append(tasks, *current)
		logs = append(logs, *log)
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit task creation: %w", err)
	}
	return tasks, logs, nil
}

func (r *Repository) get(ctx context.Context, id int64) (*Task, error) {
	return getTask(ctx, r.db, id)
}

func (r *Repository) list(ctx context.Context, options ListOptions) ([]Task, int64, error) {
	var total int64
	if err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM download_task
		WHERE (? = '' OR task_type = ?) AND (? = '' OR status = ?)
	`, options.Type, options.Type, options.Status, options.Status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tasks: %w", err)
	}

	// ponytail: fixed optional filters are enough for a local task list; build
	// query variants only if a measured table scan becomes a problem.
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+taskColumns+` FROM download_task
		WHERE (? = '' OR task_type = ?) AND (? = '' OR status = ?)
		ORDER BY id DESC LIMIT ? OFFSET ?
	`, options.Type, options.Type, options.Status, options.Status,
		options.PageSize, (options.Page-1)*options.PageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		tasks = append(tasks, *task)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate tasks: %w", err)
	}
	return tasks, total, nil
}

func (r *Repository) listLogs(ctx context.Context, taskID, afterID int64, limit int) ([]TaskLog, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+logColumns+` FROM task_log
		WHERE task_id = ? AND id > ? ORDER BY id ASC LIMIT ?
	`, taskID, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list task logs: %w", err)
	}
	defer rows.Close()

	logs := make([]TaskLog, 0)
	for rows.Next() {
		log, err := scanLog(rows)
		if err != nil {
			return nil, err
		}
		logs = append(logs, *log)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate task logs: %w", err)
	}
	return logs, nil
}

func (r *Repository) appendLog(ctx context.Context, taskID int64, level LogLevel, message string) (*TaskLog, error) {
	return appendLog(ctx, r.db, taskID, level, message)
}

func (r *Repository) recoverRunning(ctx context.Context, message string) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin task recovery: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO task_log (task_id, level, message)
		SELECT id, 'error', ? FROM download_task WHERE status = 'running'
	`, message); err != nil {
		return 0, fmt.Errorf("log interrupted tasks: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE download_task
		SET status = 'failed', download_speed_bytes = 0, error_message = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE status = 'running'
	`, message)
	if err != nil {
		return 0, fmt.Errorf("recover interrupted tasks: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count interrupted tasks: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit task recovery: %w", err)
	}
	return count, nil
}

func (r *Repository) claimPending(ctx context.Context) (*Task, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin task claim: %w", err)
	}
	defer tx.Rollback()

	var id int64
	if err := tx.QueryRowContext(ctx,
		"SELECT id FROM download_task WHERE status = 'pending' ORDER BY id ASC LIMIT 1",
	).Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("find pending task: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE download_task
		SET status = 'running', download_speed_bytes = 0, error_message = '',
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status = 'pending'
	`, id)
	if err != nil {
		return nil, fmt.Errorf("claim pending task: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("count claimed tasks: %w", err)
	}
	if count != 1 {
		return nil, ErrNotRunning
	}
	task, err := getTask(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit task claim: %w", err)
	}
	return task, nil
}

func (r *Repository) updateProgress(ctx context.Context, taskID int64, progress int, update ProgressUpdate) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE download_task
		SET progress = ?, bytes_downloaded = ?, total_bytes = ?,
			download_speed_bytes = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status = 'running'
	`, progress, update.BytesDownloaded, update.TotalBytes, update.DownloadSpeedBytes, taskID)
	if err != nil {
		return fmt.Errorf("update task progress: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count updated tasks: %w", err)
	}
	if count != 1 {
		return ErrNotRunning
	}
	return nil
}

func (r *Repository) succeed(ctx context.Context, taskID int64, outputPath string) (*TaskLog, error) {
	return r.finish(ctx, taskID, StatusSucceeded, outputPath, "", LogInfo, "任务已完成")
}

func (r *Repository) fail(ctx context.Context, taskID int64, message string) (*TaskLog, error) {
	return r.finish(ctx, taskID, StatusFailed, "", message, LogError, message)
}

func (r *Repository) finish(
	ctx context.Context,
	taskID int64,
	status Status,
	outputPath, errorMessage string,
	level LogLevel,
	logMessage string,
) (*TaskLog, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin task completion: %w", err)
	}
	defer tx.Rollback()
	progress := 0
	if status == StatusSucceeded {
		progress = 100
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE download_task
		SET status = ?, progress = CASE WHEN ? = 100 THEN 100 ELSE progress END,
			download_speed_bytes = 0, output_path = ?, error_message = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ? AND status = 'running'
	`, status, progress, outputPath, errorMessage, taskID)
	if err != nil {
		return nil, fmt.Errorf("finish task: %w", err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("count finished tasks: %w", err)
	}
	if count != 1 {
		return nil, ErrNotRunning
	}
	log, err := appendLog(ctx, tx, taskID, level, logMessage)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit task completion: %w", err)
	}
	return log, nil
}

func (r *Repository) summary(ctx context.Context) (DashboardSummary, error) {
	var summary DashboardSummary
	err := r.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN status = 'running' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'succeeded' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'running' THEN download_speed_bytes ELSE 0 END), 0)
		FROM download_task
	`).Scan(
		&summary.TotalTasks,
		&summary.RunningTasks,
		&summary.SuccessTasks,
		&summary.FailedTasks,
		&summary.DownloadSpeedBytes,
	)
	if err != nil {
		return DashboardSummary{}, fmt.Errorf("summarize tasks: %w", err)
	}
	return summary, nil
}

type rowScanner interface {
	Scan(...any) error
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type execQueryer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func getTask(ctx context.Context, db queryer, id int64) (*Task, error) {
	task, err := scanTask(db.QueryRowContext(ctx,
		"SELECT "+taskColumns+" FROM download_task WHERE id = ?", id,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return task, err
}

func appendLog(ctx context.Context, db execQueryer, taskID int64, level LogLevel, message string) (*TaskLog, error) {
	result, err := db.ExecContext(ctx,
		"INSERT INTO task_log (task_id, level, message) VALUES (?, ?, ?)",
		taskID, level, message,
	)
	if err != nil {
		return nil, fmt.Errorf("append task log: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read task log id: %w", err)
	}
	log, err := scanLog(db.QueryRowContext(ctx,
		"SELECT "+logColumns+" FROM task_log WHERE id = ?", id,
	))
	if err != nil {
		return nil, err
	}
	return log, nil
}

func scanTask(row rowScanner) (*Task, error) {
	var task Task
	var createdUnix, updatedUnix int64
	if err := row.Scan(
		&task.ID,
		&task.SourceURL,
		&task.Type,
		&task.Mode,
		&task.DetectGroupedMedia,
		&task.RangeType,
		&task.RangeStart,
		&task.RangeEnd,
		&task.IncludeDiscussion,
		&task.TargetURL,
		&task.ForwardSilent,
		&task.ForwardDropAuthor,
		&task.ForwardDropMediaCaptions,
		&task.Status,
		&task.Progress,
		&task.BytesDownloaded,
		&task.TotalBytes,
		&task.downloadSpeedBytes,
		&task.OutputPath,
		&task.ErrorMessage,
		&createdUnix,
		&updatedUnix,
	); err != nil {
		return nil, fmt.Errorf("scan task: %w", err)
	}
	task.CreatedAt = time.Unix(createdUnix, 0).UTC()
	task.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	return &task, nil
}

func scanLog(row rowScanner) (*TaskLog, error) {
	var log TaskLog
	var createdUnix int64
	if err := row.Scan(&log.ID, &log.TaskID, &log.Level, &log.Message, &createdUnix); err != nil {
		return nil, fmt.Errorf("scan task log: %w", err)
	}
	log.CreatedAt = time.Unix(createdUnix, 0).UTC()
	return &log, nil
}
