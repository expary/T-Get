package router

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/auth"
	"t-get/server/internal/config"
	"t-get/server/internal/middleware"
	"t-get/server/internal/response"
	"t-get/server/internal/settings"
	"t-get/server/internal/task"
	telegramservice "t-get/server/internal/telegram"
)

const maxLoginBody = 4 << 10

const version = "0.1.0"

type loginRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required,max=256"`
}

type userResponse struct {
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
}

type handler struct {
	auth        *auth.Service
	tasks       *task.Service
	settings    *settings.Service
	telegram    *telegramservice.Manager
	environment string
	startedAt   time.Time
}

type Services struct {
	Auth     *auth.Service
	Tasks    *task.Service
	Settings *settings.Service
	Telegram *telegramservice.Manager
}

func New(cfg config.Config, services Services) *gin.Engine {
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = true
	engine.Use(middleware.RequestLogger(), middleware.Recovery(), middleware.CORS(cfg.CORSOrigin))

	handler := &handler{
		auth:        services.Auth,
		tasks:       services.Tasks,
		settings:    services.Settings,
		telegram:    services.Telegram,
		environment: cfg.Environment,
		startedAt:   time.Now(),
	}
	v1 := engine.Group("/api/v1")
	v1.GET("/health", handler.health)
	v1.POST("/auth/login", middleware.LoginRateLimit(5, time.Minute), handler.login)
	authorized := v1.Group("")
	authorized.Use(middleware.RequireAuth(handler.auth))
	authorized.GET("/auth/me", handler.me)
	if handler.tasks != nil && handler.settings != nil && handler.telegram != nil {
		authorized.GET("/dashboard/summary", handler.dashboardSummary)
		authorized.POST("/tasks", handler.createTask)
		authorized.GET("/tasks", handler.listTasks)
		authorized.GET("/tasks/:id", handler.getTask)
		authorized.GET("/tasks/:id/logs", handler.listTaskLogs)
		authorized.GET("/tasks/:id/logs/stream", handler.streamTaskLogs)
		authorized.GET("/settings", handler.getSettings)
		authorized.GET("/settings/directories", handler.listDirectories)
		authorized.PUT("/settings", handler.updateSettings)
		authorized.PUT("/settings/general", handler.updateGeneralSettings)
		authorized.PUT("/settings/telegram-api", handler.updateTelegramAPI)
		authorized.GET("/telegram/auth/status", handler.telegramAuthStatus)
		authorized.POST("/telegram/auth/start", handler.startTelegramAuth)
		authorized.POST("/telegram/auth/qr/start", handler.startTelegramQRAuth)
		authorized.POST("/telegram/auth/code", handler.submitTelegramCode)
		authorized.POST("/telegram/auth/password", handler.submitTelegramPassword)
		authorized.POST("/telegram/auth/logout", handler.logoutTelegram)
	}

	engine.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, "接口不存在")
	})
	engine.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, "请求方法不允许")
	})
	return engine
}

func (h *handler) health(c *gin.Context) {
	if err := h.auth.Ping(c.Request.Context()); err != nil {
		slog.Error("database health check", "error", err)
		response.Error(c, http.StatusServiceUnavailable, "服务暂不可用")
		return
	}
	now := time.Now()
	response.Success(c, gin.H{
		"status":        "ok",
		"service":       "t-get-api",
		"version":       version,
		"environment":   h.environment,
		"time":          now.Format(time.RFC3339),
		"uptimeSeconds": int64(now.Sub(h.startedAt).Seconds()),
	})
}

func (h *handler) login(c *gin.Context) {
	var request loginRequest
	if !bindJSON(c, maxLoginBody, &request, "请求参数无效") {
		return
	}
	if strings.TrimSpace(request.Username) == "" {
		response.Error(c, http.StatusBadRequest, "请求参数无效")
		return
	}
	user, err := h.auth.Authenticate(c.Request.Context(), request.Username, request.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		response.Error(c, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	if err != nil {
		slog.Error("authenticate user", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	token, expiresAt, err := h.auth.Issue(user)
	if err != nil {
		slog.Error("issue token", "error", err)
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.Success(c, gin.H{
		"token":     token,
		"expiresAt": expiresAt.Format(time.RFC3339),
		"user":      adminUser(user),
	})
}

func bindJSON(c *gin.Context, maxBytes int64, value any, invalidMessage string) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
	if err := c.ShouldBindJSON(value); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			response.Error(c, http.StatusRequestEntityTooLarge, "请求体过大")
		} else {
			response.Error(c, http.StatusBadRequest, invalidMessage)
		}
		return false
	}
	return true
}

func (*handler) me(c *gin.Context) {
	user, ok := c.Get(auth.UserContextKey)
	if !ok {
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	authUser, ok := user.(*auth.User)
	if !ok {
		response.Error(c, http.StatusInternalServerError, "服务器内部错误")
		return
	}
	response.Success(c, adminUser(authUser))
}

func adminUser(user *auth.User) userResponse {
	return userResponse{Username: user.Username, DisplayName: user.DisplayName, Role: "admin"}
}
