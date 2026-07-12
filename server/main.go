package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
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

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	db, err := database.Open(cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	authService := auth.New(cfg.JWTSecret, cfg.TokenTTL, auth.NewRepository(db))
	seedCtx, cancelSeed := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelSeed()
	if err := authService.EnsureAdmin(seedCtx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return fmt.Errorf("seed admin: %w", err)
	}
	databasePath, err := filepath.Abs(cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("resolve data directory: %w", err)
	}
	dataDir := filepath.Dir(databasePath)
	defaultDownloadDir := filepath.Join(dataDir, "downloads")
	if err := os.MkdirAll(defaultDownloadDir, 0o700); err != nil {
		return fmt.Errorf("create default download directory: %w", err)
	}
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()
	settingsService := settings.New(db, defaultDownloadDir)
	telegramManager := telegramservice.NewManager(appCtx, filepath.Join(dataDir, "telegram.session"))
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := telegramManager.Close(closeCtx); err != nil {
			slog.Warn("close Telegram client", "error", err)
		}
	}()
	runtimeSettings, err := settingsService.Runtime(seedCtx)
	if err != nil {
		return fmt.Errorf("load settings: %w", err)
	}
	if runtimeSettings.APIID > 0 && runtimeSettings.APIHash != "" {
		restoreCtx, cancelRestore := context.WithTimeout(context.Background(), 15*time.Second)
		err := telegramManager.Restore(restoreCtx, telegramservice.Config{
			APIID:    runtimeSettings.APIID,
			APIHash:  runtimeSettings.APIHash,
			Phone:    runtimeSettings.Phone,
			ProxyURL: runtimeSettings.ProxyURL,
		})
		cancelRestore()
		if err != nil {
			slog.Warn("restore Telegram session", "error", err)
		}
	}
	taskService := task.NewService(
		task.NewRepository(db),
		telegramservice.NewTaskProcessor(telegramManager, settingsService),
	)
	taskService.SetConcurrency(runtimeSettings.DownloadConcurrency)
	if err := taskService.Start(appCtx); err != nil {
		return fmt.Errorf("start task worker: %w", err)
	}

	server := &http.Server{
		Addr: fmt.Sprintf("127.0.0.1:%d", cfg.Port),
		Handler: router.New(cfg, router.Services{
			Auth:     authService,
			Tasks:    taskService,
			Settings: settingsService,
			Telegram: telegramManager,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("server started", "port", cfg.Port, "environment", cfg.Environment)
		serverErr <- server.ListenAndServe()
	}()

	signalCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	select {
	case err := <-serverErr:
		cancelApp()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve: %w", err)
	case <-signalCtx.Done():
		slog.Info("server shutting down")
		cancelApp()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
