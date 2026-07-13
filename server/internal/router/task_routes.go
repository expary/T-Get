package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/response"
	"t-get/server/internal/task"
	telegramservice "t-get/server/internal/telegram"
)

const (
	maxJSONBody     = 16 << 10
	maxTaskJSONBody = 512 << 10
)

type createTaskRequest struct {
	Mode                     task.Mode      `json:"mode"`
	SourceURLs               []string       `json:"sourceUrls"`
	SourceURL                string         `json:"sourceUrl"`
	DetectGroupedMedia       bool           `json:"detectGroupedMedia"`
	RangeType                task.RangeType `json:"rangeType"`
	RangeStart               int64          `json:"rangeStart"`
	RangeEnd                 int64          `json:"rangeEnd"`
	IncludeDiscussion        bool           `json:"includeDiscussion"`
	TargetURL                string         `json:"targetUrl"`
	ForwardSilent            bool           `json:"silent"`
	ForwardDropAuthor        bool           `json:"dropAuthor"`
	ForwardDropMediaCaptions bool           `json:"dropMediaCaptions"`
	Type                     task.Type      `json:"type"`
}

func (h *handler) dashboardSummary(c *gin.Context) {
	summary, err := h.tasks.Summary(c.Request.Context())
	if err != nil {
		slog.Error("summarize tasks", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.Success(c, summary)
}

func (h *handler) createTask(c *gin.Context) {
	var request createTaskRequest
	if !bindJSON(c, maxTaskJSONBody, &request, "请求参数无效") {
		return
	}
	request.Type = task.Type(strings.TrimSpace(string(request.Type)))
	if request.Type == "" {
		request.Type = task.TypeDownload
	}
	if request.Type != task.TypeDownload && request.Type != task.TypeForward {
		response.Error(c, http.StatusBadRequest, "任务类型无效")
		return
	}
	request.Mode = task.Mode(strings.TrimSpace(string(request.Mode)))
	if request.Mode == "" && len(request.SourceURLs) > 0 {
		request.Mode = task.ModeMessages
	}
	if request.Mode == task.ModeChat {
		if request.Type != task.TypeDownload || len(request.SourceURLs) != 0 || request.DetectGroupedMedia ||
			strings.TrimSpace(request.TargetURL) != "" || request.ForwardSilent || request.ForwardDropAuthor || request.ForwardDropMediaCaptions {
			response.Error(c, http.StatusBadRequest, "群组或频道任务参数无效")
			return
		}
		sourceURL := strings.TrimSpace(request.SourceURL)
		link, err := telegramservice.ParseLink(sourceURL)
		if err != nil || link.HasMessage() {
			response.Error(c, http.StatusBadRequest, "请输入不带消息 ID 的群组或频道链接")
			return
		}
		created, err := h.tasks.CreateMany(c.Request.Context(), []task.CreateInput{{
			SourceURL:         sourceURL,
			Type:              task.TypeDownload,
			Mode:              task.ModeChat,
			RangeType:         request.RangeType,
			RangeStart:        request.RangeStart,
			RangeEnd:          request.RangeEnd,
			IncludeDiscussion: request.IncludeDiscussion,
		}})
		if err != nil {
			handleTaskError(c, err)
			return
		}
		response.Success(c, created)
		return
	}
	if request.Mode != task.ModeMessages || strings.TrimSpace(request.SourceURL) != "" || request.RangeType != "" || request.RangeStart != 0 || request.RangeEnd != 0 || request.IncludeDiscussion {
		response.Error(c, http.StatusBadRequest, "任务模式参数无效")
		return
	}
	targetURL := strings.TrimSpace(request.TargetURL)
	if request.Type == task.TypeForward {
		if _, err := telegramservice.ParseTarget(targetURL); err != nil {
			response.Error(c, http.StatusBadRequest, "请输入目标群组、频道或用户名")
			return
		}
	} else if targetURL != "" || request.ForwardSilent || request.ForwardDropAuthor || request.ForwardDropMediaCaptions {
		response.Error(c, http.StatusBadRequest, "下载任务不能包含转发参数")
		return
	}
	inputs := make([]task.CreateInput, 0, len(request.SourceURLs))
	seen := make(map[string]struct{}, len(request.SourceURLs))
	for _, raw := range request.SourceURLs {
		sourceURL := strings.TrimSpace(raw)
		if sourceURL == "" {
			continue
		}
		if _, exists := seen[sourceURL]; exists {
			continue
		}
		seen[sourceURL] = struct{}{}
		if len(inputs) == 100 {
			response.Error(c, http.StatusBadRequest, "每次最多创建 100 个任务")
			return
		}
		link, err := telegramservice.ParseLink(sourceURL)
		if err != nil || !link.HasMessage() {
			response.Error(c, http.StatusBadRequest, "请输入有效的 Telegram 消息直链")
			return
		}
		inputs = append(inputs, task.CreateInput{
			SourceURL:                sourceURL,
			Type:                     request.Type,
			Mode:                     task.ModeMessages,
			DetectGroupedMedia:       request.DetectGroupedMedia,
			TargetURL:                targetURL,
			ForwardSilent:            request.ForwardSilent,
			ForwardDropAuthor:        request.ForwardDropAuthor,
			ForwardDropMediaCaptions: request.ForwardDropMediaCaptions,
		})
	}
	if len(inputs) == 0 {
		response.Error(c, http.StatusBadRequest, "请至少输入一个 Telegram 消息直链")
		return
	}
	created, err := h.tasks.CreateMany(c.Request.Context(), inputs)
	if err != nil {
		handleTaskError(c, err)
		return
	}
	response.Success(c, created)
}

func (h *handler) listTasks(c *gin.Context) {
	page, err := optionalPositiveInt(c.Query("page"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "分页参数无效")
		return
	}
	pageSize, err := optionalPositiveInt(c.Query("pageSize"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "分页参数无效")
		return
	}
	result, err := h.tasks.List(c.Request.Context(), task.ListOptions{
		Page:     page,
		PageSize: pageSize,
		Type:     task.Type(strings.TrimSpace(c.Query("type"))),
		Status:   task.Status(strings.TrimSpace(c.Query("status"))),
	})
	if err != nil {
		handleTaskError(c, err)
		return
	}
	response.Success(c, result)
}

func (h *handler) getTask(c *gin.Context) {
	id, ok := taskID(c)
	if !ok {
		return
	}
	result, err := h.tasks.Get(c.Request.Context(), id)
	if err != nil {
		handleTaskError(c, err)
		return
	}
	response.Success(c, result)
}

func (h *handler) listTaskLogs(c *gin.Context) {
	id, ok := taskID(c)
	if !ok {
		return
	}
	afterID, err := optionalNonNegativeInt64(c.Query("afterId"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "日志游标无效")
		return
	}
	limit, err := optionalPositiveInt(c.Query("limit"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "日志数量无效")
		return
	}
	logs, err := h.tasks.Logs(c.Request.Context(), id, afterID, limit)
	if err != nil {
		handleTaskError(c, err)
		return
	}
	response.Success(c, logs)
}

func (h *handler) streamTaskLogs(c *gin.Context) {
	id, ok := taskID(c)
	if !ok {
		return
	}
	if _, err := h.tasks.Get(c.Request.Context(), id); err != nil {
		handleTaskError(c, err)
		return
	}
	afterID, err := optionalNonNegativeInt64(c.GetHeader("Last-Event-ID"))
	if err != nil {
		response.Error(c, http.StatusBadRequest, "日志游标无效")
		return
	}

	controller := http.NewResponseController(c.Writer)
	if err := controller.SetWriteDeadline(time.Time{}); err != nil {
		slog.Debug("disable SSE write deadline", "error", err)
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache, no-transform")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()

	live, unsubscribe := h.tasks.Subscribe(id)
	defer unsubscribe()
	lastSent := afterID
	for {
		logs, err := h.tasks.Logs(c.Request.Context(), id, lastSent, 500)
		if err != nil {
			return
		}
		for _, entry := range logs {
			if err := writeSSELog(c, entry); err != nil {
				return
			}
			lastSent = entry.ID
		}
		if len(logs) < 500 {
			break
		}
	}
	current, err := h.tasks.Get(c.Request.Context(), id)
	if err != nil || terminalTask(current.Status) {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case entry, open := <-live:
			if !open {
				return
			}
			if entry.ID <= lastSent {
				continue
			}
			if err := writeSSELog(c, entry); err != nil {
				return
			}
			lastSent = entry.ID
			current, err := h.tasks.Get(c.Request.Context(), id)
			if err == nil && terminalTask(current.Status) {
				return
			}
		case <-heartbeat.C:
			if _, err := c.Writer.WriteString(": keepalive\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}

func writeSSELog(c *gin.Context, entry task.TaskLog) error {
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "id: %d\nevent: log\ndata: %s\n\n", entry.ID, payload); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

func terminalTask(status task.Status) bool {
	return status == task.StatusSucceeded || status == task.StatusFailed || status == task.StatusCancelled
}

func taskID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.Error(c, http.StatusBadRequest, "任务 ID 无效")
		return 0, false
	}
	return id, true
}

func optionalPositiveInt(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, errors.New("positive integer required")
	}
	return value, nil
}

func optionalNonNegativeInt64(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, errors.New("non-negative integer required")
	}
	return value, nil
}

func handleTaskError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, task.ErrNotFound):
		response.Error(c, http.StatusNotFound, "任务不存在")
	case errors.Is(err, task.ErrInvalidType), errors.Is(err, task.ErrInvalidStatus),
		errors.Is(err, task.ErrInvalidSourceURL), errors.Is(err, task.ErrInvalidTargetURL),
		errors.Is(err, task.ErrInvalidMode), errors.Is(err, task.ErrInvalidRange),
		errors.Is(err, task.ErrInvalidForward), errors.Is(err, task.ErrInvalidPage):
		response.Error(c, http.StatusBadRequest, "请求参数无效")
	default:
		slog.Error("task request", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
	}
}
