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
	environment string
	startedAt   time.Time
}

func New(cfg config.Config, authService *auth.Service) *gin.Engine {
	engine := gin.New()
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.HandleMethodNotAllowed = true
	engine.Use(middleware.RequestLogger(), middleware.Recovery(), middleware.CORS(cfg.CORSOrigin))

	handler := &handler{
		auth:        authService,
		environment: cfg.Environment,
		startedAt:   time.Now(),
	}
	v1 := engine.Group("/api/v1")
	v1.GET("/health", handler.health)
	v1.POST("/auth/login", middleware.LoginRateLimit(5, time.Minute), handler.login)
	v1.GET("/auth/me", middleware.RequireAuth(handler.auth), handler.me)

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
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxLoginBody)
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Username) == "" {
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
