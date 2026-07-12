package router_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/auth"
	"t-get/server/internal/config"
	"t-get/server/internal/database"
	"t-get/server/internal/router"
)

func TestIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	authService := auth.New("test-secret-at-least-thirty-two-bytes", time.Hour, auth.NewRepository(db))
	if err := authService.EnsureAdmin(t.Context(), "admin", "admin123"); err != nil {
		t.Fatalf("seed test admin: %v", err)
	}
	if err := authService.EnsureAdmin(t.Context(), "other", "changed-password"); err != nil {
		t.Fatalf("repeat admin seed: %v", err)
	}
	var version, count int
	var passwordHash string
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read schema version: %v", err)
	}
	if err := db.QueryRow("SELECT COUNT(id), MIN(password_hash) FROM sys_user").Scan(&count, &passwordHash); err != nil {
		t.Fatalf("read seeded admin: %v", err)
	}
	if version != 4 || count != 1 || passwordHash == "admin123" || !strings.HasPrefix(passwordHash, "$2") {
		t.Fatalf("unexpected database seed: version=%d count=%d hash=%q", version, count, passwordHash)
	}

	engine := router.New(config.Config{
		Environment: "test",
		CORSOrigin:  "http://localhost:5173",
	}, router.Services{Auth: authService})

	t.Run("health", func(t *testing.T) {
		recorder := request(t, engine, http.MethodGet, "/api/v1/health", nil, "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
		}
		var payload struct {
			Code int `json:"code"`
			Data struct {
				Status        string `json:"status"`
				Service       string `json:"service"`
				Version       string `json:"version"`
				Environment   string `json:"environment"`
				Time          string `json:"time"`
				UptimeSeconds int64  `json:"uptimeSeconds"`
			} `json:"data"`
		}
		decode(t, recorder, &payload)
		if payload.Code != 0 || payload.Data.Status != "ok" || payload.Data.Service == "" || payload.Data.Version == "" || payload.Data.Environment != "test" || payload.Data.Time == "" || payload.Data.UptimeSeconds < 0 {
			t.Fatalf("unexpected health response: %s", recorder.Body.String())
		}
	})

	t.Run("wrong credentials", func(t *testing.T) {
		recorder := request(t, engine, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"wrong"}`), "")
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
		}
		var payload struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		decode(t, recorder, &payload)
		if payload.Code != http.StatusUnauthorized || payload.Msg == "" {
			t.Fatalf("unexpected error response: %s", recorder.Body.String())
		}
	})

	var token string
	t.Run("login", func(t *testing.T) {
		recorder := request(t, engine, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"admin123"}`), "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
		}
		var payload struct {
			Code int `json:"code"`
			Data struct {
				Token     string `json:"token"`
				ExpiresAt string `json:"expiresAt"`
				User      struct {
					Username    string `json:"username"`
					DisplayName string `json:"displayName"`
					Role        string `json:"role"`
				} `json:"user"`
			} `json:"data"`
		}
		decode(t, recorder, &payload)
		if payload.Code != 0 || payload.Data.Token == "" || payload.Data.ExpiresAt == "" || payload.Data.User.Username != "admin" || payload.Data.User.DisplayName == "" || payload.Data.User.Role != "admin" {
			t.Fatalf("unexpected login response: %s", recorder.Body.String())
		}
		token = payload.Data.Token
	})

	t.Run("me unauthorized", func(t *testing.T) {
		recorder := request(t, engine, http.MethodGet, "/api/v1/auth/me", nil, "")
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", recorder.Code, http.StatusUnauthorized)
		}
	})

	t.Run("me authorized", func(t *testing.T) {
		recorder := request(t, engine, http.MethodGet, "/api/v1/auth/me", nil, token)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusOK, recorder.Body.String())
		}
		var payload struct {
			Code int `json:"code"`
			Data struct {
				Username    string `json:"username"`
				DisplayName string `json:"displayName"`
				Role        string `json:"role"`
			} `json:"data"`
		}
		decode(t, recorder, &payload)
		if payload.Code != 0 || payload.Data.Username != "admin" || payload.Data.DisplayName == "" || payload.Data.Role != "admin" {
			t.Fatalf("unexpected me response: %s", recorder.Body.String())
		}
	})

	t.Run("disabled user invalidates token", func(t *testing.T) {
		if _, err := db.Exec("UPDATE sys_user SET status = 0, update_time = CURRENT_TIMESTAMP WHERE username = ?", "admin"); err != nil {
			t.Fatalf("disable user: %v", err)
		}
		recorder := request(t, engine, http.MethodGet, "/api/v1/auth/me", nil, token)
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusUnauthorized, recorder.Body.String())
		}
	})

	t.Run("database failure is not an authentication failure", func(t *testing.T) {
		if err := db.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}
		recorder := request(t, engine, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"admin123"}`), "")
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d: %s", recorder.Code, http.StatusInternalServerError, recorder.Body.String())
		}
		recorder = request(t, engine, http.MethodGet, "/api/v1/health", nil, "")
		if recorder.Code != http.StatusServiceUnavailable {
			t.Fatalf("health status = %d, want %d: %s", recorder.Code, http.StatusServiceUnavailable, recorder.Body.String())
		}
	})
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func request(t *testing.T, handler http.Handler, method, path string, body []byte, token string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	handler.ServeHTTP(recorder, req)
	return recorder
}
