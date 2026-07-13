package task

import (
	"context"
	"errors"
	"math"
	"time"
)

type Type string

const (
	TypeDownload   Type = "download"
	TypeForward    Type = "forward"
	TypeVideo      Type = "video"
	TypeChatExport Type = "chat_export"
)

type Mode string

const (
	ModeMessages Mode = "messages"
	ModeChat     Mode = "chat"
)

type RangeType string

const (
	RangeTime      RangeType = "time"
	RangeMessageID RangeType = "message_id"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

type LogLevel string

const (
	LogDebug LogLevel = "debug"
	LogInfo  LogLevel = "info"
	LogWarn  LogLevel = "warn"
	LogError LogLevel = "error"
)

var (
	ErrNotFound             = errors.New("task not found")
	ErrNotRunning           = errors.New("task is not running")
	ErrInvalidType          = errors.New("invalid task type")
	ErrInvalidStatus        = errors.New("invalid task status")
	ErrInvalidSourceURL     = errors.New("invalid source URL")
	ErrInvalidTargetURL     = errors.New("invalid target URL")
	ErrInvalidMode          = errors.New("invalid task mode")
	ErrInvalidRange         = errors.New("invalid task range")
	ErrInvalidForward       = errors.New("invalid forward options")
	ErrInvalidPage          = errors.New("invalid page")
	ErrInvalidProgress      = errors.New("invalid task progress")
	ErrInvalidLog           = errors.New("invalid task log")
	ErrAlreadyStarted       = errors.New("task worker already started")
	ErrProcessorUnavailable = errors.New("task processor is unavailable")
)

type Task struct {
	ID                       int64     `json:"id"`
	SourceURL                string    `json:"sourceUrl"`
	Type                     Type      `json:"type"`
	Mode                     Mode      `json:"mode"`
	DetectGroupedMedia       bool      `json:"detectGroupedMedia"`
	RangeType                RangeType `json:"rangeType"`
	RangeStart               int64     `json:"rangeStart"`
	RangeEnd                 int64     `json:"rangeEnd"`
	IncludeDiscussion        bool      `json:"includeDiscussion"`
	TargetURL                string    `json:"targetUrl"`
	ForwardSilent            bool      `json:"silent"`
	ForwardDropAuthor        bool      `json:"dropAuthor"`
	ForwardDropMediaCaptions bool      `json:"dropMediaCaptions"`
	Status                   Status    `json:"status"`
	Progress                 int       `json:"progress"`
	BytesDownloaded          int64     `json:"bytesDownloaded"`
	TotalBytes               int64     `json:"totalBytes"`
	OutputPath               string    `json:"outputPath"`
	ErrorMessage             string    `json:"errorMessage"`
	CreatedAt                time.Time `json:"createdAt"`
	UpdatedAt                time.Time `json:"updatedAt"`

	downloadSpeedBytes int64
}

type TaskLog struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"taskId"`
	Level     LogLevel  `json:"level"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"createdAt"`
}

type CreateInput struct {
	SourceURL                string
	Type                     Type
	Mode                     Mode
	DetectGroupedMedia       bool
	RangeType                RangeType
	RangeStart               int64
	RangeEnd                 int64
	IncludeDiscussion        bool
	TargetURL                string
	ForwardSilent            bool
	ForwardDropAuthor        bool
	ForwardDropMediaCaptions bool
}

type ListOptions struct {
	Page     int
	PageSize int
	Type     Type
	Status   Status
}

type TaskList struct {
	Items    []Task `json:"items"`
	Total    int64  `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
}

type DashboardSummary struct {
	TotalTasks         int64 `json:"totalTasks"`
	RunningTasks       int64 `json:"runningTasks"`
	SuccessTasks       int64 `json:"successTasks"`
	FailedTasks        int64 `json:"failedTasks"`
	DownloadSpeedBytes int64 `json:"downloadSpeedBytes"`
}

type ProgressUpdate struct {
	Completed          int64
	Total              int64
	BytesDownloaded    int64
	TotalBytes         int64
	DownloadSpeedBytes int64
}

type ProgressFunc func(ProgressUpdate) error

type LogFunc func(LogLevel, string) error

// Processor executes one Telegram task. Returned errors and log messages must
// be safe to show to an administrator and must never contain credentials.
type Processor interface {
	Process(context.Context, Task, ProgressFunc, LogFunc) (outputPath string, err error)
}

type ProcessorFunc func(context.Context, Task, ProgressFunc, LogFunc) (string, error)

func (f ProcessorFunc) Process(ctx context.Context, task Task, progress ProgressFunc, log LogFunc) (string, error) {
	return f(ctx, task, progress, log)
}

func (t Type) valid() bool {
	return t == TypeDownload || t == TypeForward || t == TypeVideo || t == TypeChatExport
}

func (t Type) creatable() bool {
	return t == TypeDownload || t == TypeForward
}

func (s Status) valid() bool {
	switch s {
	case StatusPending, StatusRunning, StatusSucceeded, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

func (l LogLevel) valid() bool {
	switch l {
	case LogDebug, LogInfo, LogWarn, LogError:
		return true
	default:
		return false
	}
}

func (m Mode) valid() bool {
	return m == ModeMessages || m == ModeChat
}

func (r RangeType) valid(start, end int64) bool {
	if start < 1 || end < start {
		return false
	}
	return (r == RangeTime || r == RangeMessageID) && end <= math.MaxInt32
}
