package middleware

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/auth"
	"t-get/server/internal/response"
)

type attempt struct {
	count int
	reset time.Time
}

func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now()
		c.Next()
		slog.Info("http request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(startedAt).Milliseconds(),
			"client_ip", remoteIP(c.Request),
		)
	}
}

func Recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("request panic", "error", recovered, "method", c.Request.Method, "path", c.Request.URL.Path)
				if !c.Writer.Written() {
					response.Error(c, http.StatusInternalServerError, "服务器内部错误")
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}

func CORS(allowedOrigin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && (allowedOrigin == "*" || origin == allowedOrigin) {
			c.Header("Access-Control-Allow-Origin", allowedOrigin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Last-Event-ID")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func LoginRateLimit(maxAttempts int, window time.Duration) gin.HandlerFunc {
	var mu sync.Mutex
	attempts := make(map[string]attempt)

	return func(c *gin.Context) {
		now := time.Now()
		clientIP := remoteIP(c.Request)
		mu.Lock()
		// ponytail: O(n) cleanup is enough for one admin; use a shared limiter when login traffic or replicas grow.
		for key, value := range attempts {
			if !now.Before(value.reset) {
				delete(attempts, key)
			}
		}
		current := attempts[clientIP]
		if current.reset.IsZero() {
			current.reset = now.Add(window)
		}
		if current.count >= maxAttempts {
			retryAfter := (current.reset.Sub(now) + time.Second - 1) / time.Second
			mu.Unlock()
			c.Header("Retry-After", strconv.FormatInt(int64(retryAfter), 10))
			response.Error(c, http.StatusTooManyRequests, "登录尝试过于频繁，请稍后再试")
			c.Abort()
			return
		}
		current.count++
		attempts[clientIP] = current
		mu.Unlock()
		c.Next()
	}
}

func RequireAuth(service *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		const prefix = "Bearer "
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, prefix) {
			unauthorized(c)
			return
		}
		claims, err := service.Parse(strings.TrimSpace(strings.TrimPrefix(header, prefix)))
		if err != nil {
			unauthorized(c)
			return
		}
		user, err := service.GetActiveUser(c.Request.Context(), claims.UserID)
		if err != nil {
			slog.Error("load authenticated user", "error", err, "user_id", claims.UserID)
			response.Error(c, http.StatusInternalServerError, "服务器内部错误")
			c.Abort()
			return
		}
		if user == nil || user.Username != claims.Username {
			unauthorized(c)
			return
		}
		c.Set(auth.UserContextKey, user)
		c.Next()
	}
}

func unauthorized(c *gin.Context) {
	response.Error(c, http.StatusUnauthorized, "未登录或令牌已失效")
	c.Abort()
}

func remoteIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err == nil {
		return host
	}
	return request.RemoteAddr
}
