package telegram

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"t-get/server/internal/settings"
	"t-get/server/internal/task"
)

type TaskProcessor struct {
	manager  *Manager
	settings *settings.Service
}

func NewTaskProcessor(manager *Manager, settingsService *settings.Service) *TaskProcessor {
	return &TaskProcessor{manager: manager, settings: settingsService}
}

func (p *TaskProcessor) Process(
	ctx context.Context,
	current task.Task,
	report task.ProgressFunc,
	writeLog task.LogFunc,
) (string, error) {
	runtime, err := p.settings.Runtime(ctx)
	if err != nil {
		return "", errors.New("读取下载设置失败")
	}
	lastAt := time.Now()
	var lastBytes int64
	var callbackErr error
	progress := func(value Progress) error {
		now := time.Now()
		elapsed := now.Sub(lastAt).Seconds()
		var speed int64
		if elapsed > 0 && value.BytesDownloaded >= lastBytes {
			speed = int64(float64(value.BytesDownloaded-lastBytes) / elapsed)
		}
		lastAt = now
		lastBytes = value.BytesDownloaded
		totalBytes := int64(0)
		if (current.Type == task.TypeVideo || current.Type == task.TypeDownload) && current.Mode != task.ModeChat {
			totalBytes = value.Total
		}
		callbackErr = report(task.ProgressUpdate{
			Completed:          value.Completed,
			Total:              value.Total,
			BytesDownloaded:    value.BytesDownloaded,
			TotalBytes:         totalBytes,
			DownloadSpeedBytes: speed,
		})
		return callbackErr
	}
	log := func(level, message string) error {
		mapped := task.LogInfo
		switch level {
		case "debug":
			mapped = task.LogDebug
		case "warn":
			mapped = task.LogWarn
		case "error":
			mapped = task.LogError
		}
		callbackErr = writeLog(mapped, message)
		return callbackErr
	}

	var outputPath string
	switch current.Type {
	case task.TypeVideo, task.TypeDownload:
		if current.Mode == task.ModeChat {
			outputPath, err = p.manager.DownloadRange(ctx, current.ID, current.SourceURL, runtime.DownloadDir, runtime.DownloadSpeedLimit, string(current.RangeType), current.RangeStart, current.RangeEnd, current.IncludeDiscussion, progress, log)
		} else {
			outputPath, err = p.manager.DownloadFiles(ctx, current.ID, current.SourceURL, runtime.DownloadDir, runtime.DownloadSpeedLimit, current.DetectGroupedMedia, progress, log)
		}
	case task.TypeForward:
		outputPath, err = p.manager.ForwardFiles(ctx, current.SourceURL, current.TargetURL, current.DetectGroupedMedia, current.ForwardSilent, current.ForwardDropAuthor, current.ForwardDropMediaCaptions, progress, log)
	case task.TypeChatExport:
		outputPath, err = p.manager.ExportChat(ctx, current.SourceURL, runtime.DownloadDir, progress, log)
	default:
		return "", errors.New("不支持的任务类型")
	}
	if callbackErr != nil {
		return "", callbackErr
	}
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			slog.Error("process Telegram task", "task_id", current.ID, "error", err)
		}
		return "", publicTaskError(err)
	}
	return outputPath, nil
}

func publicTaskError(err error) error {
	switch {
	case errors.Is(err, ErrInvalidLink):
		return errors.New("Telegram 链接格式无效")
	case errors.Is(err, ErrUnauthorized):
		return errors.New("Telegram 账号未登录，请先在设置页完成登录")
	case errors.Is(err, ErrPeerNotFound):
		return errors.New("当前 Telegram 账号无法访问该聊天")
	case errors.Is(err, ErrMessageNotFound):
		return errors.New("未找到链接对应的 Telegram 消息")
	case errors.Is(err, ErrFileNotFound):
		return errors.New("链接或指定范围内没有可处理文件")
	case errors.Is(err, ErrProtectedContent):
		return errors.New("该消息启用了内容保护，不能下载或转发")
	case errors.Is(err, ErrForwardForbidden):
		return errors.New("目标会话不允许发送该文件")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return errors.New("Telegram 操作失败，请检查账号、代理和链接后重试")
	}
}
