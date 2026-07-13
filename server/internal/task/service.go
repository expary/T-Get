package task

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	defaultLogLimit = 200
	maxLogLimit     = 500
	maxWorkers      = 8
	maxCreateBatch  = 100
)

type Service struct {
	repository  *Repository
	processor   Processor
	wake        chan struct{}
	concurrency atomic.Int64

	startMu sync.Mutex
	started bool

	subMu       sync.RWMutex
	subscribers map[int64]map[chan TaskLog]struct{}
}

func NewService(repository *Repository, processor Processor) *Service {
	service := &Service{
		repository:  repository,
		processor:   processor,
		wake:        make(chan struct{}, 1),
		subscribers: make(map[int64]map[chan TaskLog]struct{}),
	}
	service.concurrency.Store(1)
	return service
}

func (s *Service) SetConcurrency(limit int) {
	if limit < 1 {
		limit = 1
	} else if limit > maxWorkers {
		limit = maxWorkers
	}
	s.concurrency.Store(int64(limit))
	s.notifyWorker()
}

func (s *Service) Start(ctx context.Context) error {
	if s.processor == nil {
		return ErrProcessorUnavailable
	}
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.started {
		return ErrAlreadyStarted
	}
	if _, err := s.repository.recoverRunning(ctx, "服务重启，任务已中断"); err != nil {
		return err
	}
	s.started = true
	go s.run(ctx)
	s.notifyWorker()
	return nil
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*Task, error) {
	created, err := s.CreateMany(ctx, []CreateInput{input})
	if err != nil {
		return nil, err
	}
	return &created[0], nil
}

func (s *Service) CreateMany(ctx context.Context, inputs []CreateInput) ([]Task, error) {
	if len(inputs) < 1 || len(inputs) > maxCreateBatch {
		return nil, ErrInvalidSourceURL
	}
	for index := range inputs {
		inputs[index].SourceURL = strings.TrimSpace(inputs[index].SourceURL)
		inputs[index].TargetURL = strings.TrimSpace(inputs[index].TargetURL)
		if inputs[index].Mode == "" {
			inputs[index].Mode = ModeMessages
		}
		if !inputs[index].Type.creatable() {
			return nil, ErrInvalidType
		}
		if !inputs[index].Mode.valid() {
			return nil, ErrInvalidMode
		}
		if inputs[index].SourceURL == "" || utf8.RuneCountInString(inputs[index].SourceURL) > 4096 || strings.ContainsAny(inputs[index].SourceURL, "\x00\r\n") {
			return nil, ErrInvalidSourceURL
		}
		if inputs[index].Type == TypeForward {
			if inputs[index].Mode != ModeMessages {
				return nil, ErrInvalidMode
			}
			if inputs[index].TargetURL == "" || utf8.RuneCountInString(inputs[index].TargetURL) > 4096 || strings.ContainsAny(inputs[index].TargetURL, "\x00\r\n") {
				return nil, ErrInvalidTargetURL
			}
			if inputs[index].RangeType != "" || inputs[index].RangeStart != 0 || inputs[index].RangeEnd != 0 || inputs[index].IncludeDiscussion {
				return nil, ErrInvalidForward
			}
			continue
		}
		if inputs[index].TargetURL != "" || inputs[index].ForwardSilent || inputs[index].ForwardDropAuthor || inputs[index].ForwardDropMediaCaptions {
			return nil, ErrInvalidForward
		}
		if inputs[index].Mode == ModeChat {
			if !inputs[index].RangeType.valid(inputs[index].RangeStart, inputs[index].RangeEnd) || inputs[index].DetectGroupedMedia {
				return nil, ErrInvalidRange
			}
		} else if inputs[index].RangeType != "" || inputs[index].RangeStart != 0 || inputs[index].RangeEnd != 0 || inputs[index].IncludeDiscussion {
			return nil, ErrInvalidRange
		}
	}
	tasks, logs, err := s.repository.createMany(ctx, inputs)
	if err != nil {
		return nil, err
	}
	for _, log := range logs {
		s.publish(log)
	}
	s.notifyWorker()
	return tasks, nil
}

func (s *Service) List(ctx context.Context, options ListOptions) (TaskList, error) {
	if options.Page == 0 {
		options.Page = 1
	}
	if options.PageSize == 0 {
		options.PageSize = defaultPageSize
	}
	if options.Page < 1 || options.PageSize < 1 || options.PageSize > maxPageSize {
		return TaskList{}, ErrInvalidPage
	}
	if options.Type != "" && !options.Type.valid() {
		return TaskList{}, ErrInvalidType
	}
	if options.Status != "" && !options.Status.valid() {
		return TaskList{}, ErrInvalidStatus
	}
	tasks, total, err := s.repository.list(ctx, options)
	if err != nil {
		return TaskList{}, err
	}
	return TaskList{Items: tasks, Total: total, Page: options.Page, PageSize: options.PageSize}, nil
}

func (s *Service) Get(ctx context.Context, id int64) (*Task, error) {
	if id < 1 {
		return nil, ErrNotFound
	}
	task, err := s.repository.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, ErrNotFound
	}
	return task, nil
}

func (s *Service) Logs(ctx context.Context, taskID, afterID int64, limit int) ([]TaskLog, error) {
	if afterID < 0 || limit < 0 || limit > maxLogLimit {
		return nil, ErrInvalidPage
	}
	if limit == 0 {
		limit = defaultLogLimit
	}
	if _, err := s.Get(ctx, taskID); err != nil {
		return nil, err
	}
	return s.repository.listLogs(ctx, taskID, afterID, limit)
}

func (s *Service) Summary(ctx context.Context) (DashboardSummary, error) {
	return s.repository.summary(ctx)
}

func (s *Service) Subscribe(taskID int64) (<-chan TaskLog, func()) {
	logs := make(chan TaskLog, 32)
	s.subMu.Lock()
	if s.subscribers[taskID] == nil {
		s.subscribers[taskID] = make(map[chan TaskLog]struct{})
	}
	s.subscribers[taskID][logs] = struct{}{}
	s.subMu.Unlock()

	var once sync.Once
	return logs, func() {
		once.Do(func() {
			s.subMu.Lock()
			delete(s.subscribers[taskID], logs)
			if len(s.subscribers[taskID]) == 0 {
				delete(s.subscribers, taskID)
			}
			close(logs)
			s.subMu.Unlock()
		})
	}
}

func (s *Service) run(ctx context.Context) {
	done := make(chan struct{}, maxWorkers)
	running := 0
	for {
		claimFailed := false
		for running < int(s.concurrency.Load()) {
			current, err := s.repository.claimPending(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				slog.Error("claim pending task", "error", err)
				claimFailed = true
				break
			}
			if current == nil {
				break
			}
			running++
			go func(current Task) {
				s.process(ctx, current)
				select {
				case done <- struct{}{}:
				case <-ctx.Done():
				}
			}(*current)
		}
		if claimFailed {
			if !wait(ctx, time.Second) {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-done:
			running--
		}
	}
}

func (s *Service) process(ctx context.Context, current Task) {
	started, err := s.repository.appendLog(ctx, current.ID, LogInfo, "任务开始")
	if err != nil {
		slog.Error("append task start log", "task_id", current.ID, "error", err)
		s.fail(ctx, current.ID, "任务启动失败")
		return
	}
	s.publish(*started)

	progress := func(update ProgressUpdate) error {
		if update.Completed < 0 || update.Total < 0 || update.BytesDownloaded < 0 || update.TotalBytes < 0 || update.DownloadSpeedBytes < 0 ||
			(update.Total > 0 && update.Completed > update.Total) ||
			(update.TotalBytes > 0 && update.BytesDownloaded > update.TotalBytes) {
			return ErrInvalidProgress
		}
		percent := 0
		if update.Total > 0 {
			percent = int(float64(update.Completed) / float64(update.Total) * 100)
		} else if update.TotalBytes > 0 {
			percent = int(float64(update.BytesDownloaded) / float64(update.TotalBytes) * 100)
		}
		if err := s.repository.updateProgress(ctx, current.ID, percent, update); err != nil {
			return &reportError{err: err}
		}
		return nil
	}
	log := func(level LogLevel, message string) error {
		message = strings.TrimSpace(message)
		if !level.valid() || message == "" || utf8.RuneCountInString(message) > 4000 {
			return ErrInvalidLog
		}
		entry, err := s.repository.appendLog(ctx, current.ID, level, message)
		if err != nil {
			return &reportError{err: err}
		}
		s.publish(*entry)
		return nil
	}

	outputPath, processErr := s.processor.Process(ctx, current, progress, log)
	if ctx.Err() != nil {
		return
	}
	if processErr != nil {
		var reportErr *reportError
		if errors.As(processErr, &reportErr) {
			slog.Error("persist task report", "task_id", current.ID, "error", reportErr.err)
			s.fail(ctx, current.ID, "保存任务进度失败")
			return
		}
		s.fail(ctx, current.ID, safeMessage(processErr.Error(), "任务执行失败", 2000))
		return
	}
	outputPath = strings.TrimSpace(outputPath)
	if utf8.RuneCountInString(outputPath) > 4096 || strings.ContainsAny(outputPath, "\x00\r\n") {
		s.fail(ctx, current.ID, "任务输出路径无效")
		return
	}
	finished, err := s.repository.succeed(ctx, current.ID, outputPath)
	if err != nil {
		slog.Error("complete task", "task_id", current.ID, "error", err)
		return
	}
	s.publish(*finished)
}

func (s *Service) fail(ctx context.Context, taskID int64, message string) {
	log, err := s.repository.fail(ctx, taskID, message)
	if err != nil {
		slog.Error("fail task", "task_id", taskID, "error", err)
		return
	}
	s.publish(*log)
}

func (s *Service) notifyWorker() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) publish(log TaskLog) {
	s.subMu.RLock()
	defer s.subMu.RUnlock()
	for subscriber := range s.subscribers[log.TaskID] {
		// ponytail: a slow SSE client drops live events; reconnecting clients
		// replay durable logs after their last event ID.
		select {
		case subscriber <- log:
		default:
		}
	}
}

type reportError struct {
	err error
}

func (e *reportError) Error() string {
	return "persist task report: " + e.err.Error()
}

func (e *reportError) Unwrap() error {
	return e.err
}

func safeMessage(message, fallback string, maxRunes int) string {
	message = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(message, "\r", " "), "\n", " "))
	if message == "" {
		return fallback
	}
	runes := []rune(message)
	if len(runes) > maxRunes {
		message = string(runes[:maxRunes])
	}
	return message
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
