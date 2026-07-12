package router

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/response"
	"t-get/server/internal/settings"
	telegramservice "t-get/server/internal/telegram"
)

func (h *handler) getSettings(c *gin.Context) {
	view, err := h.settings.Get(c.Request.Context())
	if err != nil {
		slog.Error("load settings", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.Success(c, view)
}

func (h *handler) listDirectories(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	listing, err := h.settings.ListDirectories(c.Request.Context(), c.Query("path"))
	if err != nil {
		handleSettingsError(c, err)
		return
	}
	response.Success(c, listing)
}

func (h *handler) updateSettings(c *gin.Context) {
	var input settings.UpdateInput
	if !bindJSON(c, maxJSONBody, &input, "请求参数无效") {
		return
	}
	view, err := h.settings.Update(c.Request.Context(), input)
	if err != nil {
		handleSettingsError(c, err)
		return
	}
	h.tasks.SetConcurrency(view.DownloadConcurrency)
	response.Success(c, view)
}

func (h *handler) updateGeneralSettings(c *gin.Context) {
	var request settings.GeneralInput
	if !bindJSON(c, maxJSONBody, &request, "设置参数无效") {
		return
	}
	view, err := h.settings.UpdateGeneral(c.Request.Context(), request)
	if err != nil {
		handleSettingsError(c, err)
		return
	}
	h.tasks.SetConcurrency(view.DownloadConcurrency)
	response.Success(c, view)
}

func (h *handler) updateTelegramAPI(c *gin.Context) {
	var request settings.TelegramAPIInput
	if !bindJSON(c, maxLoginBody, &request, "Telegram API 参数无效") {
		return
	}
	view, err := h.settings.UpdateTelegramAPI(c.Request.Context(), request)
	if err != nil {
		handleSettingsError(c, err)
		return
	}
	response.Success(c, view)
}

func (h *handler) telegramAuthStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.Success(c, h.telegram.Status())
}

func (h *handler) startTelegramAuth(c *gin.Context) {
	var request struct {
		Phone string `json:"phone" binding:"required,max=32"`
	}
	if !bindJSON(c, maxLoginBody, &request, "手机号无效") {
		return
	}
	runtime, err := h.settings.Runtime(c.Request.Context())
	if err != nil {
		slog.Error("load Telegram settings", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	phone := strings.TrimSpace(request.Phone)
	if runtime.APIID <= 0 || runtime.APIHash == "" {
		response.Error(c, http.StatusBadRequest, "请先保存 Telegram API 凭据")
		return
	}
	if err := h.settings.UpdatePhone(c.Request.Context(), phone); err != nil {
		handleSettingsError(c, err)
		return
	}
	err = h.telegram.Start(c.Request.Context(), telegramservice.Config{
		APIID:    runtime.APIID,
		APIHash:  runtime.APIHash,
		Phone:    phone,
		ProxyURL: runtime.ProxyURL,
	})
	if err != nil {
		handleTelegramError(c, err)
		return
	}
	response.Success(c, h.telegram.Status())
}

func (h *handler) startTelegramQRAuth(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runtime, err := h.settings.Runtime(c.Request.Context())
	if err != nil {
		slog.Error("load Telegram settings", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	if runtime.APIID <= 0 || runtime.APIHash == "" {
		response.Error(c, http.StatusBadRequest, "请先保存 Telegram API 凭据")
		return
	}
	if err := h.telegram.StartQR(c.Request.Context(), telegramservice.Config{
		APIID:    runtime.APIID,
		APIHash:  runtime.APIHash,
		ProxyURL: runtime.ProxyURL,
	}); err != nil {
		handleTelegramError(c, err)
		return
	}
	response.Success(c, h.telegram.Status())
}

func (h *handler) submitTelegramCode(c *gin.Context) {
	var request struct {
		Code string `json:"code" binding:"required,max=8"`
	}
	if !bindJSON(c, maxLoginBody, &request, "验证码无效") {
		return
	}
	if err := h.telegram.SubmitCode(c.Request.Context(), request.Code); err != nil {
		handleTelegramError(c, err)
		return
	}
	response.Success(c, h.telegram.Status())
}

func (h *handler) submitTelegramPassword(c *gin.Context) {
	var request struct {
		Password string `json:"password" binding:"required,max=256"`
	}
	if !bindJSON(c, maxLoginBody, &request, "二步验证密码无效") {
		return
	}
	if err := h.telegram.SubmitPassword(c.Request.Context(), request.Password); err != nil {
		handleTelegramError(c, err)
		return
	}
	response.Success(c, h.telegram.Status())
}

func (h *handler) logoutTelegram(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if err := h.telegram.Logout(c.Request.Context()); err != nil {
		handleTelegramError(c, err)
		return
	}
	response.Success(c, h.telegram.Status())
}

func handleSettingsError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, settings.ErrInvalidDownloadDir):
		response.Error(c, http.StatusBadRequest, "下载目录无效")
	case errors.Is(err, settings.ErrInvalidProxy):
		response.Error(c, http.StatusBadRequest, "代理地址无效")
	case errors.Is(err, settings.ErrInvalidConcurrency):
		response.Error(c, http.StatusBadRequest, "下载并发数必须在 1 到 8 之间")
	case errors.Is(err, settings.ErrInvalidSpeedLimit):
		response.Error(c, http.StatusBadRequest, "下载速度限制无效")
	case errors.Is(err, settings.ErrInvalidAPIID):
		response.Error(c, http.StatusBadRequest, "Telegram API ID 无效")
	case errors.Is(err, settings.ErrInvalidAPIHash):
		response.Error(c, http.StatusBadRequest, "Telegram API Hash 无效")
	case errors.Is(err, settings.ErrInvalidPhone):
		response.Error(c, http.StatusBadRequest, "Telegram 手机号无效")
	case errors.Is(err, settings.ErrDirectoryNotFound):
		response.Error(c, http.StatusNotFound, "目录不存在")
	case errors.Is(err, settings.ErrDirectoryUnreadable):
		response.Error(c, http.StatusForbidden, "目录不可访问")
	default:
		slog.Error("update settings", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
	}
}

func handleTelegramError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, telegramservice.ErrNotConfigured):
		response.Error(c, http.StatusBadRequest, "请先保存完整的 Telegram 账号设置")
	case errors.Is(err, telegramservice.ErrInvalidCode):
		response.Error(c, http.StatusBadRequest, "验证码无效或已过期")
	case errors.Is(err, telegramservice.ErrInvalidPassword):
		response.Error(c, http.StatusBadRequest, "二步验证密码错误")
	case errors.Is(err, telegramservice.ErrCodeNotExpected),
		errors.Is(err, telegramservice.ErrPasswordNotExpected):
		response.Error(c, http.StatusConflict, "Telegram 登录状态已变化，请刷新后重试")
	case errors.Is(err, telegramservice.ErrSessionCleanup):
		slog.Error("clean Telegram session", "error", err)
		response.Error(c, http.StatusInternalServerError, "本地会话清理失败")
	case errors.Is(err, context.DeadlineExceeded):
		response.Error(c, http.StatusGatewayTimeout, "Telegram 连接超时")
	case errors.Is(err, context.Canceled):
		return
	default:
		slog.Error("Telegram authentication", "error", err)
		response.Error(c, http.StatusBadGateway, "Telegram 连接失败，请检查网络和代理设置")
	}
}
