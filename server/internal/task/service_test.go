package task

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"testing"
	"time"

	"t-get/server/internal/database"
)

func TestServiceRecoversAndProcessesPendingTask(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	repository := NewRepository(db)

	progressed := make(chan struct{})
	release := make(chan struct{})
	processor := ProcessorFunc(func(
		ctx context.Context,
		current Task,
		progress ProgressFunc,
		log LogFunc,
	) (string, error) {
		if current.Type != TypeChatExport {
			return "", errors.New("unexpected task type")
		}
		if err := log(LogInfo, "正在导出聊天记录"); err != nil {
			return "", err
		}
		if err := progress(ProgressUpdate{
			BytesDownloaded:    50,
			TotalBytes:         100,
			DownloadSpeedBytes: 128,
		}); err != nil {
			return "", err
		}
		close(progressed)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-release:
		}
		if err := progress(ProgressUpdate{BytesDownloaded: 100, TotalBytes: 100}); err != nil {
			return "", err
		}
		return "/tmp/chat.json", nil
	})
	service := NewService(repository, processor)

	interrupted, err := service.Create(t.Context(), CreateInput{
		SourceURL: "https://t.me/example/1",
		Type:      TypeDownload,
	})
	if err != nil {
		t.Fatalf("create interrupted task: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		UPDATE download_task
		SET status = 'running', download_speed_bytes = 999
		WHERE id = ?
	`, interrupted.ID); err != nil {
		t.Fatalf("mark task running: %v", err)
	}
	result, err := db.ExecContext(t.Context(), `
		INSERT INTO download_task (source_url, task_type)
		VALUES ('https://t.me/example-chat', 'chat_export')
	`)
	if err != nil {
		t.Fatalf("seed historical task: %v", err)
	}
	pendingID, err := result.LastInsertId()
	if err != nil {
		t.Fatalf("read historical task id: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `
		INSERT INTO task_log (task_id, level, message) VALUES (?, 'info', '任务已创建')
	`, pendingID); err != nil {
		t.Fatalf("seed historical task log: %v", err)
	}
	pending, err := repository.get(t.Context(), pendingID)
	if err != nil {
		t.Fatalf("read historical task: %v", err)
	}
	liveLogs, unsubscribe := service.Subscribe(pending.ID)
	defer unsubscribe()

	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	if err := service.Start(workerCtx); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	if err := service.Start(workerCtx); !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("second start error = %v, want ErrAlreadyStarted", err)
	}

	select {
	case <-progressed:
	case <-time.After(2 * time.Second):
		t.Fatal("processor did not report progress")
	}
	summary, err := service.Summary(t.Context())
	if err != nil {
		t.Fatalf("summarize running tasks: %v", err)
	}
	if summary.TotalTasks != 2 || summary.RunningTasks != 1 || summary.FailedTasks != 1 || summary.DownloadSpeedBytes != 128 {
		t.Fatalf("unexpected running summary: %+v", summary)
	}
	close(release)

	finished := waitForStatus(t, service, pending.ID, StatusSucceeded)
	if finished.Progress != 100 || finished.BytesDownloaded != 100 || finished.TotalBytes != 100 || finished.OutputPath != "/tmp/chat.json" || finished.ErrorMessage != "" {
		t.Fatalf("unexpected finished task: %+v", finished)
	}
	failed := waitForStatus(t, service, interrupted.ID, StatusFailed)
	if failed.ErrorMessage == "" {
		t.Fatal("interrupted task has no error message")
	}

	foundLiveLog := false
	deadline := time.After(2 * time.Second)
	for !foundLiveLog {
		select {
		case entry := <-liveLogs:
			foundLiveLog = entry.Message == "正在导出聊天记录"
		case <-deadline:
			t.Fatal("expected processor log was not broadcast")
		}
	}

	logs, err := service.Logs(t.Context(), pending.ID, 0, 0)
	if err != nil {
		t.Fatalf("list task logs: %v", err)
	}
	if len(logs) < 4 || logs[0].Message != "任务已创建" || logs[len(logs)-1].Message != "任务已完成" {
		t.Fatalf("unexpected task logs: %+v", logs)
	}
	list, err := service.List(t.Context(), ListOptions{Type: TypeChatExport, Status: StatusSucceeded})
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].ID != pending.ID || list.Page != 1 || list.PageSize != defaultPageSize {
		t.Fatalf("unexpected task list: %+v", list)
	}
	summary, err = service.Summary(t.Context())
	if err != nil {
		t.Fatalf("summarize completed tasks: %v", err)
	}
	if summary.TotalTasks != 2 || summary.RunningTasks != 0 || summary.SuccessTasks != 1 || summary.FailedTasks != 1 || summary.DownloadSpeedBytes != 0 {
		t.Fatalf("unexpected completed summary: %+v", summary)
	}
}

func TestServiceAppliesConcurrencyChanges(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	started := make(chan int64, 3)
	releases := make(map[int64]chan struct{}, 3)
	processor := ProcessorFunc(func(ctx context.Context, current Task, _ ProgressFunc, _ LogFunc) (string, error) {
		started <- current.ID
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-releases[current.ID]:
			return "/tmp/output", nil
		}
	})
	service := NewService(NewRepository(db), processor)
	tasks := make([]*Task, 3)
	for index := range tasks {
		tasks[index], err = service.Create(t.Context(), CreateInput{
			SourceURL: "https://t.me/example/" + string(rune('1'+index)),
			Type:      TypeDownload,
		})
		if err != nil {
			t.Fatalf("create task %d: %v", index, err)
		}
		releases[tasks[index].ID] = make(chan struct{})
	}
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	if err := service.Start(workerCtx); err != nil {
		t.Fatalf("start worker: %v", err)
	}
	nextStarted := func(message string) int64 {
		select {
		case id := <-started:
			return id
		case <-time.After(2 * time.Second):
			t.Fatal(message)
			return 0
		}
	}

	first := nextStarted("first task did not start")
	select {
	case id := <-started:
		t.Fatalf("task %d started while concurrency was 1", id)
	case <-time.After(100 * time.Millisecond):
	}
	service.SetConcurrency(2)
	second := nextStarted("second task did not start after increasing concurrency")
	service.SetConcurrency(1)
	close(releases[first])
	select {
	case id := <-started:
		t.Fatalf("task %d started before running count fell below the new limit", id)
	case <-time.After(100 * time.Millisecond):
	}
	close(releases[second])
	third := nextStarted("third task did not start after a worker became available")
	close(releases[third])
	for _, current := range tasks {
		waitForStatus(t, service, current.ID, StatusSucceeded)
	}
}

func TestServiceValidatesInputs(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	service := NewService(NewRepository(db), nil)

	if err := service.Start(t.Context()); !errors.Is(err, ErrProcessorUnavailable) {
		t.Fatalf("start error = %v, want ErrProcessorUnavailable", err)
	}
	tests := []struct {
		name  string
		input []CreateInput
		want  error
	}{
		{name: "empty batch", want: ErrInvalidSourceURL},
		{name: "unknown type", input: []CreateInput{{SourceURL: "url", Type: "other"}}, want: ErrInvalidType},
		{name: "historical video retired", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeVideo}}, want: ErrInvalidType},
		{name: "chat export retired", input: []CreateInput{{SourceURL: "https://t.me/example", Type: TypeChatExport}}, want: ErrInvalidType},
		{name: "unknown mode", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeDownload, Mode: "other"}}, want: ErrInvalidMode},
		{name: "message task with range", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeDownload, Mode: ModeMessages, RangeType: RangeTime, RangeStart: 1, RangeEnd: 2}}, want: ErrInvalidRange},
		{name: "chat without range", input: []CreateInput{{SourceURL: "https://t.me/example", Type: TypeDownload, Mode: ModeChat}}, want: ErrInvalidRange},
		{name: "chat reversed range", input: []CreateInput{{SourceURL: "https://t.me/example", Type: TypeDownload, Mode: ModeChat, RangeType: RangeTime, RangeStart: 2, RangeEnd: 1}}, want: ErrInvalidRange},
		{name: "chat ID overflow", input: []CreateInput{{SourceURL: "https://t.me/example", Type: TypeDownload, Mode: ModeChat, RangeType: RangeMessageID, RangeStart: 1, RangeEnd: math.MaxInt32 + 1}}, want: ErrInvalidRange},
		{name: "chat grouped media", input: []CreateInput{{SourceURL: "https://t.me/example", Type: TypeDownload, Mode: ModeChat, RangeType: RangeMessageID, RangeStart: 1, RangeEnd: 2, DetectGroupedMedia: true}}, want: ErrInvalidRange},
		{name: "download with target", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeDownload, TargetURL: "https://t.me/target"}}, want: ErrInvalidForward},
		{name: "forward without target", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeForward}}, want: ErrInvalidTargetURL},
		{name: "forward chat mode", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeForward, Mode: ModeChat, TargetURL: "https://t.me/target"}}, want: ErrInvalidMode},
		{name: "forward with range", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeForward, TargetURL: "https://t.me/target", RangeType: RangeTime, RangeStart: 1, RangeEnd: 2}}, want: ErrInvalidForward},
		{name: "blank source", input: []CreateInput{{SourceURL: " ", Type: TypeDownload}}, want: ErrInvalidSourceURL},
		{name: "invalid second source", input: []CreateInput{{SourceURL: "https://t.me/example/1", Type: TypeDownload}, {SourceURL: "\n", Type: TypeDownload}}, want: ErrInvalidSourceURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := service.CreateMany(t.Context(), tt.input); !errors.Is(err, tt.want) {
				t.Fatalf("CreateMany() error = %v, want %v", err, tt.want)
			}
		})
	}
	var count int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM download_task").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid batches created tasks: count=%d error=%v", count, err)
	}
	created, err := service.CreateMany(t.Context(), []CreateInput{{
		SourceURL:          " https://t.me/example/1 ",
		Type:               TypeDownload,
		DetectGroupedMedia: true,
	}})
	if err != nil || len(created) != 1 || created[0].SourceURL != "https://t.me/example/1" || created[0].Mode != ModeMessages || !created[0].DetectGroupedMedia {
		t.Fatalf("CreateMany() = (%+v, %v)", created, err)
	}
	chat, err := service.Create(t.Context(), CreateInput{
		SourceURL:         "https://t.me/example",
		Type:              TypeDownload,
		Mode:              ModeChat,
		RangeType:         RangeMessageID,
		RangeStart:        10,
		RangeEnd:          20,
		IncludeDiscussion: true,
	})
	if err != nil || chat.Mode != ModeChat || chat.RangeType != RangeMessageID || chat.RangeStart != 10 || chat.RangeEnd != 20 || !chat.IncludeDiscussion {
		t.Fatalf("Create(chat) = (%+v, %v)", chat, err)
	}
	forwarded, err := service.Create(t.Context(), CreateInput{
		SourceURL:                "https://t.me/example/1",
		Type:                     TypeForward,
		TargetURL:                " https://t.me/target ",
		ForwardSilent:            true,
		ForwardDropMediaCaptions: true,
	})
	if err != nil || forwarded.Type != TypeForward || forwarded.Mode != ModeMessages || forwarded.TargetURL != "https://t.me/target" || !forwarded.ForwardSilent || forwarded.ForwardDropAuthor || !forwarded.ForwardDropMediaCaptions {
		t.Fatalf("Create(forward) = (%+v, %v)", forwarded, err)
	}
	if _, err := service.List(t.Context(), ListOptions{Page: -1}); !errors.Is(err, ErrInvalidPage) {
		t.Fatalf("list error = %v, want ErrInvalidPage", err)
	}
}

func waitForStatus(t *testing.T, service *Service, id int64, status Status) *Task {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		current, err := service.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("get task: %v", err)
		}
		if current.Status == status {
			return current
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %d did not reach status %s", id, status)
	return nil
}
