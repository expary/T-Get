package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"t-get/server/internal/auth"
	"t-get/server/internal/config"
	"t-get/server/internal/database"
	"t-get/server/internal/router"
	"t-get/server/internal/settings"
	"t-get/server/internal/task"
	telegramservice "t-get/server/internal/telegram"
)

func TestTaskAndSettingsRoutes(t *testing.T) {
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
	lifecycle, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	settingsService := settings.New(db, filepath.Join(t.TempDir(), "downloads"))
	telegramManager := telegramservice.NewManager(lifecycle, filepath.Join(t.TempDir(), "telegram.session"))
	outputPath := filepath.Join(t.TempDir(), "video.mp4")
	processor := task.ProcessorFunc(func(
		_ context.Context,
		_ task.Task,
		progress task.ProgressFunc,
		log task.LogFunc,
	) (string, error) {
		if err := log(task.LogInfo, "正在处理测试任务"); err != nil {
			return "", err
		}
		if err := progress(task.ProgressUpdate{Completed: 1, Total: 1, BytesDownloaded: 1, TotalBytes: 1}); err != nil {
			return "", err
		}
		return outputPath, nil
	})
	taskService := task.NewService(task.NewRepository(db), processor)
	taskService.SetConcurrency(settings.DefaultDownloadConcurrency)
	if err := taskService.Start(lifecycle); err != nil {
		t.Fatalf("start task worker: %v", err)
	}
	engine := router.New(config.Config{Environment: "test", CORSOrigin: "http://localhost:5173"}, router.Services{
		Auth: authService, Tasks: taskService, Settings: settingsService, Telegram: telegramManager,
	})

	unauthorized := request(t, engine, http.MethodGet, "/api/v1/dashboard/summary", nil, "")
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized summary status = %d", unauthorized.Code)
	}
	token := loginToken(t, engine)

	settingsResponse := request(t, engine, http.MethodGet, "/api/v1/settings", nil, token)
	if settingsResponse.Code != http.StatusOK || strings.Contains(settingsResponse.Body.String(), "apiHash\":\"012") {
		t.Fatalf("unexpected settings response: %s", settingsResponse.Body.String())
	}
	missingQRConfig := request(t, engine, http.MethodPost, "/api/v1/telegram/auth/qr/start", nil, token)
	if missingQRConfig.Code != http.StatusBadRequest || missingQRConfig.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("QR start without API credentials: status=%d headers=%v body=%s", missingQRConfig.Code, missingQRConfig.Header(), missingQRConfig.Body.String())
	}
	oversized := request(t, engine, http.MethodPut, "/api/v1/settings/telegram-api", []byte(`{"apiId":12345,"apiHash":"`+strings.Repeat("a", 5000)+`"}`), token)
	if oversized.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized Telegram API settings status = %d: %s", oversized.Code, oversized.Body.String())
	}
	apiSaved := request(t, engine, http.MethodPut, "/api/v1/settings/telegram-api", []byte(`{"apiId":12345,"apiHash":"0123456789abcdef0123456789abcdef"}`), token)
	if apiSaved.Code != http.StatusOK || strings.Contains(apiSaved.Body.String(), "0123456789abcdef") || !strings.Contains(apiSaved.Body.String(), `"hasApiHash":true`) {
		t.Fatalf("unexpected Telegram API settings: %s", apiSaved.Body.String())
	}
	generalDir := filepath.Join(t.TempDir(), "separate-downloads")
	generalBody, err := json.Marshal(settings.GeneralInput{
		DownloadDir:         generalDir,
		ProxyURL:            "socks5h://127.0.0.1:1080",
		DownloadConcurrency: 3,
		DownloadSpeedLimit:  2 << 20,
	})
	if err != nil {
		t.Fatalf("encode general settings: %v", err)
	}
	generalSaved := request(t, engine, http.MethodPut, "/api/v1/settings/general", generalBody, token)
	if generalSaved.Code != http.StatusOK || !strings.Contains(generalSaved.Body.String(), `"apiId":12345`) || !strings.Contains(generalSaved.Body.String(), `"downloadConcurrency":3`) || !strings.Contains(generalSaved.Body.String(), `"downloadSpeedLimit":2097152`) {
		t.Fatalf("unexpected general settings: %s", generalSaved.Body.String())
	}
	invalidGeneralBody, err := json.Marshal(settings.GeneralInput{
		DownloadDir:         generalDir,
		DownloadConcurrency: settings.MaxDownloadConcurrency + 1,
	})
	if err != nil {
		t.Fatalf("encode invalid general settings: %v", err)
	}
	invalidGeneral := request(t, engine, http.MethodPut, "/api/v1/settings/general", invalidGeneralBody, token)
	if invalidGeneral.Code != http.StatusBadRequest {
		t.Fatalf("invalid general settings status = %d: %s", invalidGeneral.Code, invalidGeneral.Body.String())
	}
	if err := os.Mkdir(filepath.Join(generalDir, "child"), 0o700); err != nil {
		t.Fatalf("create directory fixture: %v", err)
	}
	directoriesResponse := request(t, engine, http.MethodGet, "/api/v1/settings/directories?path="+url.QueryEscape(generalDir), nil, token)
	if directoriesResponse.Code != http.StatusOK || directoriesResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list directories: status=%d headers=%v body=%s", directoriesResponse.Code, directoriesResponse.Header(), directoriesResponse.Body.String())
	}
	var directoriesPayload struct {
		Data settings.DirectoryListing `json:"data"`
	}
	decode(t, directoriesResponse, &directoriesPayload)
	if len(directoriesPayload.Data.Directories) != 1 || directoriesPayload.Data.Directories[0].Name != "child" {
		t.Fatalf("unexpected directory listing: %+v", directoriesPayload.Data)
	}
	apiID := 12345
	settingsBody, err := json.Marshal(settings.UpdateInput{
		DownloadDir:         filepath.Join(t.TempDir(), "downloads"),
		ProxyURL:            "socks5://127.0.0.1:1080",
		DownloadConcurrency: 2,
		DownloadSpeedLimit:  1 << 20,
		APIID:               &apiID,
		APIHash:             "0123456789abcdef0123456789abcdef",
		Phone:               "+8613800000000",
	})
	if err != nil {
		t.Fatalf("encode settings: %v", err)
	}
	saved := request(t, engine, http.MethodPut, "/api/v1/settings", settingsBody, token)
	if saved.Code != http.StatusOK || strings.Contains(saved.Body.String(), "0123456789abcdef") || !strings.Contains(saved.Body.String(), `"hasApiHash":true`) {
		t.Fatalf("unexpected saved settings: %s", saved.Body.String())
	}

	invalid := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"sourceUrls":["https://t.me/example_channel/1","https://example.com/1"],"detectGroupedMedia":true}`), token)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid task status = %d: %s", invalid.Code, invalid.Body.String())
	}
	var taskCount int
	if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM download_task").Scan(&taskCount); err != nil || taskCount != 0 {
		t.Fatalf("invalid batch created tasks: count=%d error=%v", taskCount, err)
	}
	retiredType := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"sourceUrls":["https://t.me/example_channel/1"],"type":"chat_export"}`), token)
	if retiredType.Code != http.StatusBadRequest {
		t.Fatalf("retired task type status = %d: %s", retiredType.Code, retiredType.Body.String())
	}
	retiredVideo := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"sourceUrls":["https://t.me/example_channel/1"],"type":"video"}`), token)
	if retiredVideo.Code != http.StatusBadRequest {
		t.Fatalf("retired video type status = %d: %s", retiredVideo.Code, retiredVideo.Body.String())
	}
	invalidChat := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"mode":"chat","sourceUrl":"https://t.me/example_channel/1","rangeType":"message_id","rangeStart":1,"rangeEnd":10}`), token)
	if invalidChat.Code != http.StatusBadRequest {
		t.Fatalf("invalid chat task status = %d: %s", invalidChat.Code, invalidChat.Body.String())
	}
	chatCreated := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"mode":"chat","sourceUrl":"https://t.me/example_channel","rangeType":"time","rangeStart":1700000000,"rangeEnd":1700003600,"includeDiscussion":true}`), token)
	if chatCreated.Code != http.StatusOK {
		t.Fatalf("create chat task status = %d: %s", chatCreated.Code, chatCreated.Body.String())
	}
	var chatPayload struct {
		Data []task.Task `json:"data"`
	}
	decode(t, chatCreated, &chatPayload)
	if len(chatPayload.Data) != 1 || chatPayload.Data[0].Mode != task.ModeChat || chatPayload.Data[0].RangeType != task.RangeTime || chatPayload.Data[0].RangeStart != 1700000000 || chatPayload.Data[0].RangeEnd != 1700003600 || !chatPayload.Data[0].IncludeDiscussion {
		t.Fatalf("unexpected chat task: %+v", chatPayload.Data)
	}
	waitForTaskStatus(t, taskService, chatPayload.Data[0].ID, task.StatusSucceeded)
	created := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"sourceUrls":["https://t.me/example_channel/1"," https://t.me/example_channel/1 ","","https://t.me/example_channel/2"],"detectGroupedMedia":true}`), token)
	if created.Code != http.StatusOK {
		t.Fatalf("create task status = %d: %s", created.Code, created.Body.String())
	}
	var createdPayload struct {
		Data []task.Task `json:"data"`
	}
	decode(t, created, &createdPayload)
	if len(createdPayload.Data) != 2 {
		t.Fatalf("created tasks = %+v", createdPayload.Data)
	}
	for _, current := range createdPayload.Data {
		if current.Type != task.TypeDownload || !current.DetectGroupedMedia {
			t.Fatalf("unexpected created task: %+v", current)
		}
		waitForTaskStatus(t, taskService, current.ID, task.StatusSucceeded)
	}
	missingTarget := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"type":"forward","mode":"messages","sourceUrls":["https://t.me/example_channel/3"]}`), token)
	if missingTarget.Code != http.StatusBadRequest {
		t.Fatalf("forward without target status = %d: %s", missingTarget.Code, missingTarget.Body.String())
	}
	forwardCreated := request(t, engine, http.MethodPost, "/api/v1/tasks", []byte(`{"type":"forward","mode":"messages","sourceUrls":["https://t.me/example_channel/3"],"targetUrl":"@target_channel","silent":true,"dropMediaCaptions":true}`), token)
	if forwardCreated.Code != http.StatusOK {
		t.Fatalf("create forward task status = %d: %s", forwardCreated.Code, forwardCreated.Body.String())
	}
	var forwardPayload struct {
		Data []task.Task `json:"data"`
	}
	decode(t, forwardCreated, &forwardPayload)
	if len(forwardPayload.Data) != 1 || forwardPayload.Data[0].Type != task.TypeForward || forwardPayload.Data[0].TargetURL != "@target_channel" || !forwardPayload.Data[0].ForwardSilent || forwardPayload.Data[0].ForwardDropAuthor || !forwardPayload.Data[0].ForwardDropMediaCaptions {
		t.Fatalf("unexpected forward task: %+v", forwardPayload.Data)
	}
	waitForTaskStatus(t, taskService, forwardPayload.Data[0].ID, task.StatusSucceeded)

	listed := request(t, engine, http.MethodGet, "/api/v1/tasks?page=1&pageSize=20", nil, token)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"total":4`) {
		t.Fatalf("unexpected task list: %s", listed.Body.String())
	}
	logs := request(t, engine, http.MethodGet, "/api/v1/tasks/"+strconv.FormatInt(createdPayload.Data[0].ID, 10)+"/logs", nil, token)
	if logs.Code != http.StatusOK || !strings.Contains(logs.Body.String(), "任务已完成") {
		t.Fatalf("unexpected task logs: %s", logs.Body.String())
	}
	stream := request(t, engine, http.MethodGet, "/api/v1/tasks/"+strconv.FormatInt(createdPayload.Data[0].ID, 10)+"/logs/stream", nil, token)
	if stream.Code != http.StatusOK || !strings.HasPrefix(stream.Header().Get("Content-Type"), "text/event-stream") || !strings.Contains(stream.Body.String(), "event: log") {
		t.Fatalf("unexpected task log stream: status=%d headers=%v body=%s", stream.Code, stream.Header(), stream.Body.String())
	}
	status := request(t, engine, http.MethodGet, "/api/v1/telegram/auth/status", nil, token)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"status":"logged_out"`) {
		t.Fatalf("unexpected Telegram status: %s", status.Body.String())
	}
	logout := request(t, engine, http.MethodPost, "/api/v1/telegram/auth/logout", nil, token)
	if logout.Code != http.StatusOK || logout.Header().Get("Cache-Control") != "no-store" || !strings.Contains(logout.Body.String(), `"status":"logged_out"`) {
		t.Fatalf("unexpected Telegram logout: status=%d headers=%v body=%s", logout.Code, logout.Header(), logout.Body.String())
	}
}

func loginToken(t *testing.T, engine http.Handler) string {
	t.Helper()
	result := request(t, engine, http.MethodPost, "/api/v1/auth/login", []byte(`{"username":"admin","password":"admin123"}`), "")
	if result.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", result.Code, result.Body.String())
	}
	var payload struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	decode(t, result, &payload)
	return payload.Data.Token
}

func waitForTaskStatus(t *testing.T, service *task.Service, id int64, status task.Status) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		current, err := service.Get(t.Context(), id)
		if err != nil {
			t.Fatalf("get task: %v", err)
		}
		if current.Status == status {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %d did not reach %s", id, status)
}
